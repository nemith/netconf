#!/usr/bin/env bash
# Invoked by run.sh with the DUT credentials and test timeouts.
set -euo pipefail

target=$1
shift
command -v yq >/dev/null
artifacts=${NETCONF_ARTIFACTS_DIR:?}
mkdir -p "$artifacts"
cluster=(kubectl --context="${NETCONF_C9S_CONTEXT:?}")
namespace=$(echo '{"apiVersion":"v1","kind":"Namespace","metadata":{"generateName":"netconf-inttest-"}}' |
    "${cluster[@]}" create -f - -o jsonpath='{.metadata.name}')
lab=("${cluster[@]}" --namespace="$namespace")
cleanup() {
    status=$?
    trap - EXIT
    set +e
    if [[ -n ${forward:-} ]]; then kill "$forward"; fi
    if [[ -n ${relay:-} ]]; then kill "$relay"; fi
    "${lab[@]}" logs deployment/dut >"$artifacts/dut.log" 2>&1
    "${lab[@]}" get events >"$artifacts/events.log" 2>&1
    "${cluster[@]}" delete namespace "$namespace" --wait=false || status=1
    exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# Reuse the local lab's image settings and inline its config for the remote node.
yq '
    .topology.nodes.dut |
    .image = strenv(NETCONF_DUT_IMAGE) |
    with(select(.kind == "juniper_cjunosevolved");
        .["startup-config"] = load_str(strenv(NETCONF_CJUNOS_CONFIG)) |
        .env.CPTX_EVOVM_EXT_INTF = "eth0"
    ) |
    .ports = ["830/tcp"] |
    .devices = ["/dev/kvm", "/dev/net/tun"] |
    .env.CLAB_LABEL_CLAB_NODE_KIND = .kind |
    {"name": "netconf", "topology": {"nodes": {"dut": .}}} | @yaml |
    {"apiVersion": "c9s.run/v1alpha1", "kind": "Topology", "metadata": {"name": "netconf"},
     "spec": {
        "definition": {"containerlab": .},
        "deployment": {"resources": {"dut": {"requests": {"cpu": "4", "memory": "10Gi"}}}},
        "expose": {"disableAutoExpose": true, "exposeType": "ClusterIP"}
     }}
' "inttest/topologies/$target.clab.yml" | "${lab[@]}" create -f -
"${lab[@]}" wait --for=create deployment/dut --timeout=2m
"${lab[@]}" rollout status deployment/dut --timeout=10m

if [[ "$target" == cjunosevolved ]]; then
    # kubectl forwards to pod loopback. The image moves the management IP into
    # the guest, so bridge loopback to that IP with the image's copy of socat.
    address=$("${lab[@]}" get nodes.c9s.run dut -o jsonpath='{.status.directManagement.ipv4}')
    ip=${address%/*}
    : "${ip:?missing guest management address}"
    "${lab[@]}" exec deployment/dut -- socat TCP4-LISTEN:830,bind=127.0.0.1,reuseaddr,fork \
        "TCP4:$ip:830,connect-timeout=2" >"$artifacts/relay.log" 2>&1 &
    relay=$!
fi
"${lab[@]}" port-forward --address 127.0.0.1 service/dut "${NETCONF_DUT_SSHPORT:?}:830" \
    >"$artifacts/forward.log" 2>&1 &
forward=$!
# Never run the write tests against an unrelated listener on a busy local port.
wait_for_forward() {
    for ((i=0; i<30; i++)); do
        kill -0 "$forward" 2>/dev/null || break
        if grep -q '^Forwarding from ' "$artifacts/forward.log"; then
            if [[ -z ${relay:-} ]]; then return 0; fi
            kill -0 "$relay" 2>/dev/null || break
            if "${lab[@]}" exec deployment/dut -- nc -z 127.0.0.1 830; then return 0; fi
        fi
        sleep 1
    done
    cat "$artifacts/forward.log" >&2
    if [[ -n ${relay:-} ]]; then cat "$artifacts/relay.log" >&2; fi
    return 1
}
wait_for_forward
export NETCONF_DUT_SSHHOST=127.0.0.1
go test -tags=inttest -race -count=1 -timeout=20m -v ./inttest "$@" 2>&1 | tee "$artifacts/tests.log"
