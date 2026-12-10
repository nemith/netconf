# Integration testing

The integration suite talks to real NETCONF servers over SSH. Containerlab 0.83.0
replaces the old Docker Compose setup and supplies each vendor's management
bootstrap configuration. Each run starts one disposable DUT, waits for a complete
NETCONF hello, tests it, saves diagnostics, and destroys the lab.

## DUTs

| Target | Containerlab kind | Image | KVM | Default credentials |
| --- | --- | --- | --- | --- |
| `netopeer2` | `linux` | Built locally: Netopeer2 2.8.21 | No | `netconf` / `netconf` |
| `srlinux` | `nokia_srlinux` | `ghcr.io/nokia/srlinux:26.7.2-519` | No | `admin` / `NokiaSrl1!` |
| `ceos` | `arista_ceos` | Set `NETCONF_DUT_IMAGE` to an imported cEOS-lab image | No | `admin` / `admin` |
| `crpd` | `juniper_crpd` | Set `NETCONF_DUT_IMAGE` to a cRPD image | No | `root` / `clab123` |
| `vsrx` | `juniper_vsrx` | Set `NETCONF_DUT_IMAGE` to a vrnetlab vSRX image | Yes | `admin` / `admin@123` |
| `c8000v` | `cisco_c8000v` | Set `NETCONF_DUT_IMAGE` to a vrnetlab C8000v image | Yes | `admin` / `admin` |

Netopeer2 and SR Linux use publicly available software. The Netopeer2 Dockerfile
pins the release's matching libyang, libnetconf2, and sysrepo dependencies and
initializes sysrepo at runtime. Vendor images are supplied by the caller; there
are no hard-coded private registry tags or old cSRX/ConfD images. Choose explicit
version tags or digests when configuring those images.

Containerlab enables NETCONF for cEOS, cRPD, and SR Linux. The C8000v topology adds
`netconf-yang` to its bootstrap configuration. cRPD supports NETCONF; the old
README's statement that it did not is obsolete. See the upstream
[cEOS](https://containerlab.dev/manual/kinds/ceos/),
[cRPD](https://containerlab.dev/manual/kinds/crpd/),
[SR Linux](https://containerlab.dev/manual/kinds/srl/),
[vSRX](https://containerlab.dev/manual/kinds/vr-vsrx/), and
[C8000v](https://containerlab.dev/manual/kinds/vr-c8000v/) instructions for images.
Build VM images with [srl-labs/vrnetlab](https://github.com/srl-labs/vrnetlab) before
running the tests; the test workflow does not download vendor installation media.

## Run a disposable lab

Use a Linux Docker host with Go from `go.mod`, Containerlab 0.83.0, and sudo access.
VM targets also require Python 3 and usable `/dev/kvm` on an x86_64 host. The KVM
preflight creates a VM through the KVM API and fails if acceleration is unavailable.
The native public DUTs can also run on ARM64 Linux.

```sh
bash inttest/run.sh netopeer2
bash inttest/run.sh srlinux
NETCONF_DUT_IMAGE=ceos:YOUR_VERSION bash inttest/run.sh ceos
NETCONF_DUT_IMAGE=vrnetlab/vr-vsrx:YOUR_VERSION bash inttest/run.sh vsrx
NETCONF_DUT_IMAGE=vrnetlab/vr-c8000v:YOUR_VERSION bash inttest/run.sh c8000v
```

`just inttest` runs both public DUTs; `just inttest/vsrx` runs a configured vSRX.
Additional arguments go to `go test`, for example:

```sh
bash inttest/run.sh netopeer2 -run 'TestSSH/1.1'
```

NETCONF is published on loopback port 1830. Set `NETCONF_DUT_SSHPORT` to use
another host port (including when running labs concurrently). The runner creates
a unique lab name and cleans it up on success, failure, or interruption.
Logs are written to `out/inttest/TARGET/`; override with `NETCONF_ARTIFACTS_DIR`.
Containerlab requires local Docker access; run the script on the Docker host.
For macOS, use a Linux VM as described in the
[Containerlab installation guide](https://containerlab.dev/install/).

The shipped credentials and disabled Netopeer2 NACM are only for disposable labs.
SSH host-key verification is disabled in this test harness. Wire capture is opt-in
with `NETCONF_DUT_DEBUG=1`; it can contain the device's configuration.

## GitHub Actions

The `Integration Tests` workflow always runs Netopeer2 and SR Linux, including on
fork PRs. Unit tests remain in `Validate`. To expand the matrix, set repository
variables to images available to the runner:

| Repository variable | Added target |
| --- | --- |
| `NETCONF_CEOS_IMAGE` | `ceos` |
| `NETCONF_CRPD_IMAGE` | `crpd` |
| `NETCONF_VSRX_IMAGE` | `vsrx` |
| `NETCONF_C8000V_IMAGE` | `c8000v` |

Configured vendor targets run on pushes to main, same-repository PRs, and manual
workflow dispatch. Fork PRs use only the public targets. For private GHCR images,
grant this repository's `GITHUB_TOKEN` read access to the image package. Images
in other registries must be publicly readable in CI; locally, authenticate with
`docker login` before running the script.

Each DUT has a separate `ubuntu-24.04` job with `fail-fast: false`. VM jobs enable
access to `/dev/kvm` and verify it before deployment. GitHub-hosted Linux runners
provide [hardware-accelerated virtualization](https://github.blog/changelog/2024-04-02-github-actions-hardware-accelerated-android-virtualization-now-available/);
the preflight catches unavailable KVM instead of booting a slow software-emulated
VM. vSRX and C8000v use 2 vCPUs and 4 GiB each. XRv9k needs substantially more RAM;
vJunos-router has an additional nested VM and is not selected for hosted CI.

The workflow pins Containerlab and verifies its release checksums. It uploads
logs even when tests or deployment fail. No image publishing is part of this
workflow. Updating vendor versions only requires changing the repository variable.

## Test an existing device

No lab tooling is needed to run the suite directly:

```sh
NETCONF_DUT_SSHHOST=mydut \
NETCONF_DUT_SSHPORT=830 \
NETCONF_DUT_SSHUSER=netconf \
NETCONF_DUT_SSHPASS=password \
NETCONF_DUT_FLAVOR=junos \
go test -tags=inttest -race -count=1 -timeout=20m -v ./inttest
```

| Variable | Meaning |
| --- | --- |
| `NETCONF_DUT_SSHHOST` | Required host/address |
| `NETCONF_DUT_SSHPORT` | Port, defaults to 830 directly or 1830 through the lab runner |
| `NETCONF_DUT_SSHUSER` | Required username |
| `NETCONF_DUT_SSHPASS` | Password; supports SSH password and keyboard-interactive authentication |
| `NETCONF_DUT_SSHKEYFILE` | Unencrypted private key, used when no password is supplied |
| `NETCONF_DUT_FLAVOR` | `junos` enables the Junos command test |
| `NETCONF_DUT_READY_TIMEOUT` | Positive Go duration; default 5m directly, 10m for lab boot |
| `NETCONF_DUT_RPC_TIMEOUT` | Positive Go duration; default 30s for connection, RPC, and cleanup |
| `NETCONF_DUT_DEBUG` | `1` logs NETCONF wire traffic |

The suite requires the `inttest` build tag. Missing connection settings fail
explicitly, so an integration job cannot pass by skipping every test. It performs
read operations only: hello/close, running/candidate/startup `get-config`, empty
subtree `get`, XPath, with-defaults, invalid-datastore RPC errors followed by a
successful request, mixed concurrent success/error replies, pooled session reuse
and replacement after closing an acquired session, and Junos `show version`.
Both NETCONF 1.0 and 1.1 are exercised by advertising one base version
at a time. Unsupported versions and optional capabilities are explicitly skipped.
All connections, requests, and cleanup have deadlines. The process timeout is a
final guard. This suite does not cover TLS, notifications, or configuration writes.
