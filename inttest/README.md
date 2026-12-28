# Integration testing

The integration suite talks to real NETCONF servers over SSH. Containerlab 0.83.0
replaces the old Docker Compose setup and supplies each vendor's management
bootstrap configuration. Each run starts one device under test (DUT), waits for
a complete NETCONF hello, runs the tests, saves diagnostics, and destroys the lab.

## DUTs

| Target | Containerlab kind | Image | KVM | Default credentials |
| --- | --- | --- | --- | --- |
| `netopeer2` | `linux` | Built locally: Netopeer2 2.8.21 | No | `netconf` / `netconf` |
| `clixon` | `linux` | Built locally from Clixon and CLIgen 7.9.0 | No | `netconf` / `netconf` |
| `srlinux` | `nokia_srlinux` | `ghcr.io/nokia/srlinux:26.7.2-519` | No | `admin` / `NokiaSrl1!` |
| `ceos` | `arista_ceos` | Set `NETCONF_DUT_IMAGE` to an imported cEOS-lab image | No | `admin` / `admin` |
| `crpd` | `juniper_crpd` | Set `NETCONF_DUT_IMAGE` to a cRPD image | No | `root` / `clab123` |
| `cjunosevolved`, `cjunosevolved-rfc` | `juniper_cjunosevolved` | Load `cjunosevolved:26.2R1.7-EVO` locally or set `NETCONF_DUT_IMAGE` | Yes | `admin` / `admin@123` |
| `n9kv` | `cisco_n9kv` | `vrnetlab/cisco_n9kv:9300v64-lite-10.7.1` or set `NETCONF_DUT_IMAGE` | Yes | `admin` / `admin` |
| `ocnos` | `ipinfusion_ocnos` | `vrnetlab/ipinfusion_ocnos:7.1.0-254` or set `NETCONF_DUT_IMAGE` | Yes | `admin` / `admin@123` |
| `vsrx` | `juniper_vsrx` | Set `NETCONF_DUT_IMAGE` to a vrnetlab vSRX image | Yes | `admin` / `admin@123` |
| `c8000v` | `cisco_c8000v` | Set `NETCONF_DUT_IMAGE` to a vrnetlab C8000v image | Yes | `admin` / `admin` |

Netopeer2, Clixon and SR Linux use publicly available software. The Netopeer2 Dockerfile
pins the release's matching libyang, libnetconf2, and sysrepo dependencies and
initializes sysrepo at runtime. For local runs, supply vendor images with
explicit version tags or digests.

Containerlab enables NETCONF for cEOS, cRPD, and SR Linux. The C8000v topology adds
`netconf-yang` to its bootstrap configuration. cRPD supports NETCONF; the old
README's statement that it did not is obsolete. See the upstream
[cEOS](https://containerlab.dev/manual/kinds/ceos/),
[cRPD](https://containerlab.dev/manual/kinds/crpd/),
[SR Linux](https://containerlab.dev/manual/kinds/srl/),
[vSRX](https://containerlab.dev/manual/kinds/vr-vsrx/), and
[C8000v](https://containerlab.dev/manual/kinds/vr-c8000v/) instructions for images.
Build vSRX and C8000v images with [srl-labs/vrnetlab](https://github.com/srl-labs/vrnetlab) before
running the tests; the test workflow does not download vendor installation media.

## Run the tests with Containerlab

Use a Linux Docker host with Go from `go.mod`, Containerlab 0.83.0, and sudo access.
VM targets also require Python 3 and usable `/dev/kvm` on an x86_64 host. The KVM
preflight creates a VM through the KVM API and fails if acceleration is unavailable.
The native public DUTs can also run on ARM64 Linux.

```sh
bash inttest/run.sh netopeer2
bash inttest/run.sh clixon
bash inttest/run.sh srlinux
NETCONF_DUT_IMAGE=ceos:YOUR_VERSION bash inttest/run.sh ceos
NETCONF_DUT_IMAGE=vrnetlab/vr-vsrx:YOUR_VERSION bash inttest/run.sh vsrx
NETCONF_DUT_IMAGE=vrnetlab/vr-c8000v:YOUR_VERSION bash inttest/run.sh c8000v
```

`just inttest` runs all three public DUTs. `just inttest/vsrx` runs a configured vSRX.
The runner passes extra arguments to `go test`. By default it runs both suites.

```sh
bash inttest/run.sh netopeer2 -run '^TestRO'
bash inttest/run.sh srlinux -run '^TestRW'
bash inttest/run.sh netopeer2 -run '^TestRWCommit$/^1[.]1$'
```

### Clixon

Run `just inttest/clixon` to build the image and test NETCONF 1.0 and 1.1.
The Dockerfile verifies both source archives against pinned SHA-256 checksums.
OpenSSH starts `clixon_netconf` as its NETCONF subsystem. A small backend
plugin registers the NETCONF stream for subscription tests.

Clixon 7.9.0 uses the stream discovery namespace for `create-subscription`.
An empty-filter `get` includes operational state, so the empty subtree test
uses `get-config`. The `kill-session` test checks that the caller can acquire
the target's previously locked candidate datastore. The target's SSH channel
stays open after Clixon releases the lock.

### Cisco Nexus 9300v Lite

Build the [Nexus 9000v](https://containerlab.dev/manual/kinds/vr-n9kv/) image
from a licensed NX-OS disk outside this repository. The vrnetlab build uses
the filename after `n9kv-` as the tag. From the netconf checkout, run

```sh
git clone https://github.com/srl-labs/vrnetlab.git ../vrnetlab
git -C ../vrnetlab checkout 2b7ad93ada49f87543a46fead60c6a266eb46d57
cp ~/Downloads/nexus9300v64-lite.10.7.1.qcow2 \
    ../vrnetlab/cisco/n9kv/n9kv-9300v64-lite-10.7.1.qcow2
make -C ../vrnetlab/cisco/n9kv docker-image DOCKER_PLATFORM=linux/amd64
just inttest/n9kv
```

The Lite topology uses two vCPUs and 6 GiB of guest RAM. The vrnetlab
bootstrap enables NETCONF and forwards TCP port 830 to the guest.

NX-OS 10.7.1 advertises both NETCONF versions but closes the connection on
a 1.0-only hello. The suite probes 1.0 once and skips its subtests on that
disconnect. A successful probe enables the full 1.0 suite.

NX-OS requires subtree filters for configuration reads and subscriptions.
The tests read the system name and subscribe to Ethernet1/1 state changes.
NX-OS accepts validation of candidate only when `<validate>` inherits its
namespace from `<rpc>`. This test uses `Session.Call` directly because
`rpc.Validate` repeats the namespace declaration.

### IP Infusion OcNOS

Build the [OcNOS](https://containerlab.dev/manual/kinds/ipinfusion-ocnos/)
container from the SP PLUS 7.1.0-254 KVM disk. Use the same vrnetlab checkout
as the Nexus build above. Keep the original filename when decompressing so
the build can extract the image tag.

```sh
xz -dc ~/Downloads/OcNOS-SP-PLUS-x86-7.1.0-254-GA.qcow2.xz \
    > ../vrnetlab/ipinfusion/ocnos/OcNOS-SP-PLUS-x86-7.1.0-254-GA.qcow2
make -C ../vrnetlab/ipinfusion/ocnos docker-image DOCKER_PLATFORM=linux/amd64
just inttest/ocnos
```

The VM uses two vCPUs and 4 GiB of RAM. vrnetlab enables NETCONF over SSH
in the management VRF and forwards TCP port 830 to the guest.

OcNOS 7.1.0-254 supports NETCONF 1.0 and 1.1. The suite validates candidate
because OcNOS rejects validation of running. The `ocnos` flavor skips
`TestRWEditConfigDiscardChanges`. On this release, `discard-changes` returns
`<ok/>` but leaves the hostname edit in candidate, and a later commit applies
it. The commit, confirmed commit cancellation and startup tests still run.

### cJunos Evolved

Load the [Juniper cJunos Evolved](https://containerlab.dev/manual/kinds/cjunosevolved/)
Docker archive on the x86_64 Linux host running Containerlab. The image starts
its own KVM guest. Allow at least four vCPUs and 8 GiB of available memory.

```sh
docker load -i ~/Downloads/cJunosEvolved-26.2R1.7-EVO.tar.gz
just inttest/cjunosevolved-rfc -run '^Test(RO|RW)Junos'
just inttest/cjunosevolved-rfc
just inttest/cjunosevolved
```

Both targets use the same image, topology and `junos` flavor. They run in
separate labs with different NETCONF settings on 26.2R1.7-EVO.

| Target | NETCONF configuration | Versions tested |
| --- | --- | --- |
| `cjunosevolved` | SSH with native Junos responses | 1.0 |
| `cjunosevolved-rfc` | SSH with `rfc-compliant` and `version-1.1` | 1.0 and 1.1 |

The lab boots the BX model with only the management interface. The image
replaces `FXP0ADDR` in the startup config with the assigned address. The
config enables NETCONF over SSH on port 830. Junos Evolved needs both
[`rfc-compliant` and `version-1.1`](https://www.juniper.net/documentation/us/en/software/junos/cli-reference/topics/ref/statement/netconf-edit-system-services.html)
to advertise NETCONF 1.1. The Junos tests run
`show version` and `get-software-information` over each advertised version. Set
`NETCONF_DUT_IMAGE` to use another tag that supports these settings.

The Junos operational tests also check chassis inventory, a typed loopback
interface reply and a route summary. `TestRWJunosPrivateConfiguration` opens a
private configuration, loads and reads back a hostname, runs a commit check,
closes the private configuration and verifies the committed hostname is unchanged.

On 26.2R1.7-EVO, `get` returns `database-status-information` even with an
empty subtree filter, and `validate` rejects `running`. The Junos tests check
the empty filter with `get-config` and validate `candidate` instead.

### Run cJunos, Nexus or OcNOS on Clabernetes

To run from a workstation without KVM, use a cluster with Clabernetes
(`c9s.run/v1alpha1`), x86 KVM workers and a registry accessible to the cluster.
Install `kubectl` and Mike Farah's `yq` v4 locally. The example assumes the
image is already in your registry.

```sh
NETCONF_C9S_CONTEXT=my-context \
NETCONF_DUT_IMAGE=registry.example.com/netconf/cjunosevolved:26.2R1.7-EVO \
just inttest/cjunosevolved-rfc

NETCONF_C9S_CONTEXT=my-context \
NETCONF_DUT_IMAGE=registry.example.com/netconf/n9kv:9300v64-lite-10.7.1 \
just inttest/n9kv

NETCONF_C9S_CONTEXT=my-context \
NETCONF_DUT_IMAGE=registry.example.com/netconf/ocnos:7.1.0-254 \
just inttest/ocnos
```

The runner creates a temporary namespace, requests four CPUs and 10 GiB of
memory, and forwards a local port to the guest. cJunos uses an extra `socat` relay.
It saves logs locally and deletes the namespace on exit. The registry image
remains available for later runs.

### NMDA device support

The Netopeer2 2.8.21 fixture enables the `ietf-netconf-nmda` module with
`origin` and `with-defaults`. Exercise both [RFC 8526](https://www.rfc-editor.org/rfc/rfc8526.html)
operations over NETCONF 1.0 and 1.1 with the following command.

```sh
bash inttest/run.sh netopeer2 -run '^Test(ROGetData|RWEditData)$'
```

`TestROGetData` reads the YANG library content ID from operational state.
`TestRWEditData` locks candidate, edits the test marker, reads it back with
an XPath filter, checks running, and discards the edit before unlocking.
Use a disposable DUT with no pending candidate changes.

[SR Linux 26.7](https://documentation.nokia.com/srlinux/26-7/books/system-mgmt/netconf.html)
also documents both operations. The NMDA tests currently target Netopeer2
and skip other images. Check the device's YANG library for module and
feature support when adding another target.

### Lab environment

NETCONF is published on loopback port 1830. Set `NETCONF_DUT_SSHPORT` to use
another host port (including when running labs concurrently). The runner creates
a unique lab name and cleans it up on success, failure, or interruption.
Logs are written to `out/inttest/TARGET/`; override with `NETCONF_ARTIFACTS_DIR`.
Containerlab requires local Docker access; run the script on the Docker host.
For macOS, use a Linux VM as described in the
[Containerlab installation guide](https://containerlab.dev/install/).

The harness uses the credentials listed above and disables SSH host-key
verification. The Netopeer2 image disables NACM. Wire capture is opt-in with
`NETCONF_DUT_DEBUG=1` and can include the device's configuration.

## RO and RW tests

Each scenario is a top-level Go test with a subtest for each supported NETCONF
version. Select a suite by prefix or a single scenario by name.

| Selector | Operations |
| --- | --- |
| `-run '^TestRO'` | Hello and close, session pooling, reads and filters, validation of running, error handling, concurrent reads, and Junos `show version` via both `command` and `get-software-information` |
| `-run '^TestRW'` | Subscriptions, session termination, locks, candidate edits, commits, rollback, and startup configuration |

RO tests leave configuration unchanged. RW tests open their own sessions.
`TestRWKillSession` terminates a second session opened by the test and verifies
the caller can still read configuration. On Netopeer2, `TestRWCreateSubscription`
also checks the session ID in a session-start notification.

Configuration tests lock candidate and read the original value from running.
They use the shared Netopeer2 and Clixon `marker` leaf, SR Linux's system location,
the NX-OS system name, the OcNOS `ipi-system` hostname, or the cEOS OpenConfig
hostname. Tests that commit a change restore the original value or remove the
leaf if it was initially absent.

**Startup tests replace the entire startup configuration.** `TestRWCopyConfig`
copies running to startup. `TestRWDeleteConfig` also deletes startup on Netopeer2 and Clixon.
Both tests restore the original leaf in running and copy running to startup
again. Any previous differences between startup and running are lost. To omit
these two tests, pass `-skip '^TestRW(Copy|Delete)Config$'`.

## GitHub Actions

The integration matrix in [integration.yaml](../.github/workflows/integration.yaml)
lists each target and image explicitly. Every job logs in to GHCR with the
workflow token and runs its target. The token needs read access to the cEOS,
cJunos, n9kv and OcNOS packages.

Each DUT has a separate `ubuntu-24.04` job with `fail-fast: false`. VM jobs enable
access to `/dev/kvm` and verify it before deployment. GitHub-hosted Linux runners
provide [hardware-accelerated virtualization](https://github.blog/changelog/2024-04-02-github-actions-hardware-accelerated-android-virtualization-now-available/);
the preflight catches unavailable KVM instead of booting a slow software-emulated
VM. vSRX and C8000v use 2 vCPUs and 4 GiB each. XRv9k needs substantially more RAM;
vJunos-router has an additional nested VM and is not selected for hosted CI.

The workflow pins Containerlab and verifies its release checksums. It uploads
logs even when tests or deployment fail. No image publishing is part of this
workflow.

## Test an existing device

Direct runs use the same [RO and RW tests](#ro-and-rw-tests) as Containerlab.
This example runs only RO tests.

```sh
NETCONF_DUT_SSHHOST=mydut \
NETCONF_DUT_SSHPORT=830 \
NETCONF_DUT_SSHUSER=netconf \
NETCONF_DUT_SSHPASS=password \
NETCONF_DUT_FLAVOR=junos \
go test -tags=inttest -race -count=1 -timeout=20m -v ./inttest -run '^TestRO'
```

| Variable | Meaning |
| --- | --- |
| `NETCONF_DUT_SSHHOST` | Required host/address |
| `NETCONF_DUT_SSHPORT` | Port, defaults to 830 directly or 1830 through the lab runner |
| `NETCONF_DUT_SSHUSER` | Required username |
| `NETCONF_DUT_SSHPASS` | Password; supports SSH password and keyboard-interactive authentication |
| `NETCONF_DUT_SSHKEYFILE` | Unencrypted private key, used when no password is supplied |
| `NETCONF_DUT_FLAVOR` | `junos` enables native Junos tests for each advertised NETCONF version. `netopeer2`, `clixon`, `srlinux`, `nxos`, `ocnos`, and `eos` select the corresponding datastore fixture |
| `NETCONF_DUT_READY_TIMEOUT` | Positive Go duration; default 5m directly, 10m for lab boot |
| `NETCONF_DUT_RPC_TIMEOUT` | Positive Go duration; default 30s for connection, RPC, and cleanup |
| `NETCONF_DUT_DEBUG` | `1` logs NETCONF wire traffic |

The suite requires the `inttest` build tag. Missing connection settings fail
explicitly. Both NETCONF 1.0 and 1.1 are exercised by advertising one base version
at a time. Unsupported versions and optional capabilities are explicitly skipped.
All connections, requests, and cleanup have deadlines. The process timeout is a
final guard. This suite does not cover TLS.
