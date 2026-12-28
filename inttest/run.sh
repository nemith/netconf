#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
target=${1:?Usage: bash inttest/run.sh TARGET}
shift

command -v go >/dev/null
c9s=false
if [[ -n "${NETCONF_C9S_CONTEXT:-}" ]]; then
    case "${target%-rfc}" in
        cjunosevolved|n9kv|ocnos)
            : "${NETCONF_DUT_IMAGE:?Set NETCONF_DUT_IMAGE to an image accessible to the cluster}"
            c9s=true
            ;;
    esac
fi
if ! "$c9s"; then
    command -v containerlab >/dev/null
    docker info >/dev/null
fi

export NETCONF_DUT_SSHHOST=${NETCONF_DUT_SSHHOST:-127.0.0.1}
export NETCONF_DUT_SSHPORT=${NETCONF_DUT_SSHPORT:-1830}
export NETCONF_DUT_READY_TIMEOUT=${NETCONF_DUT_READY_TIMEOUT:-10m}
export NETCONF_DUT_RPC_TIMEOUT=${NETCONF_DUT_RPC_TIMEOUT:-30s}
kvm=false
topology_name="${target%-rfc}"

build_fixture() {
    local image=$1
    NETCONF_DUT_IMAGE=${NETCONF_DUT_IMAGE:-$image}
    if [[ "$NETCONF_DUT_IMAGE" == "$image" ]]; then
        docker build -f "inttest/Dockerfile.$target" -t "$image" inttest
    fi
}

case "$target" in
    netopeer2)
        build_fixture netconf-netopeer2:2.8.21
        user=netconf password=netconf flavor=netopeer2 topology_name=linux
        ;;
    clixon)
        build_fixture netconf-clixon:7.9.0
        user=netconf password=netconf flavor=clixon topology_name=linux
        ;;
    srlinux)
        export NETCONF_DUT_IMAGE=${NETCONF_DUT_IMAGE:-ghcr.io/nokia/srlinux:26.7.2-519}
        user=admin password=NokiaSrl1! flavor=srlinux
        ;;
    ceos)
        : "${NETCONF_DUT_IMAGE:?Set NETCONF_DUT_IMAGE to an imported cEOS-lab image}"
        user=admin password=admin flavor=eos
        ;;
    crpd)
        : "${NETCONF_DUT_IMAGE:?Set NETCONF_DUT_IMAGE to an imported cRPD image}"
        user=root password=clab123 flavor=junos
        ;;
    cjunosevolved|cjunosevolved-rfc)
        export NETCONF_CJUNOS_CONFIG="$PWD/inttest/configs/$target.cfg"
        NETCONF_DUT_IMAGE=${NETCONF_DUT_IMAGE:-cjunosevolved:26.2R1.7-EVO}
        user=admin password=admin@123 flavor=junos kvm=true
        ;;
    n9kv)
        NETCONF_DUT_IMAGE=${NETCONF_DUT_IMAGE:-vrnetlab/cisco_n9kv:9300v64-lite-10.7.1}
        user=admin password=admin flavor=nxos kvm=true
        ;;
    ocnos)
        NETCONF_DUT_IMAGE=${NETCONF_DUT_IMAGE:-vrnetlab/ipinfusion_ocnos:7.1.0-254}
        user=admin password=admin@123 flavor=ocnos kvm=true
        ;;
    vsrx)
        : "${NETCONF_DUT_IMAGE:?Set NETCONF_DUT_IMAGE to a vrnetlab vSRX image}"
        user=admin password=admin@123 flavor=junos kvm=true
        ;;
    c8000v)
        : "${NETCONF_DUT_IMAGE:?Set NETCONF_DUT_IMAGE to a vrnetlab C8000v image}"
        user=admin password=admin flavor=iosxe kvm=true
        ;;
    *) echo "Unknown DUT: $target (choose netopeer2, clixon, srlinux, ceos, crpd, cjunosevolved, cjunosevolved-rfc, n9kv, ocnos, vsrx, c8000v)" >&2; exit 2 ;;
esac
export NETCONF_DUT_IMAGE
export NETCONF_DUT_SSHUSER=${NETCONF_DUT_SSHUSER:-$user}
export NETCONF_DUT_SSHPASS=${NETCONF_DUT_SSHPASS:-$password}
export NETCONF_DUT_FLAVOR=$flavor

if "$c9s"; then
    export NETCONF_ARTIFACTS_DIR=${NETCONF_ARTIFACTS_DIR:-"$PWD/out/inttest/$target"}
    exec bash inttest/c9s.sh "$topology_name" "$@"
fi

if "$kvm"; then
    # Fail before pulling/booting a large VM; never silently fall back to TCG.
    python3 inttest/check-kvm.py
fi

clab() {
    if (( EUID == 0 )); then
        containerlab "$@"
    else
        sudo -E env "DOCKER_CONFIG=${DOCKER_CONFIG:-$HOME/.docker}" containerlab "$@"
    fi
}
name="netconf-${target}-$$"
# Put the name in the topology so deploy and destroy resolve the same lab.
export NETCONF_LAB_NAME=$name
topology="inttest/topologies/$topology_name.clab.yml"
artifacts=${NETCONF_ARTIFACTS_DIR:-"$PWD/out/inttest/$target"}
mkdir -p "$artifacts"

cleanup() {
    status=$?
    trap - EXIT
    set +e
    docker logs "clab-${name}-dut" >"$artifacts/dut.log" 2>&1
    docker inspect "clab-${name}-dut" >"$artifacts/dut.json" 2>&1
    clab destroy --topo "$topology" --cleanup >"$artifacts/destroy.log" 2>&1
    cleanup_status=$?
    if (( cleanup_status != 0 )); then
        cat "$artifacts/destroy.log" >&2
        if (( status == 0 )); then status=$cleanup_status; fi
    fi
    exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

clab deploy --topo "$topology" --timeout 15m 2>&1 | tee "$artifacts/deploy.log"
# TestMain waits for a complete SSH + NETCONF hello, not just an open TCP port.
go test -tags=inttest -race -count=1 -timeout=20m -v ./inttest "$@" 2>&1 | tee "$artifacts/tests.log"
