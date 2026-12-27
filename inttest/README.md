# Integration testing

The integration suite talks to real NETCONF servers over SSH. Containerlab 0.83.0
replaces the old Docker Compose setup and supplies each vendor's management
bootstrap configuration. Each run starts one device under test (DUT), waits for
a complete NETCONF hello, runs the tests, saves diagnostics, and destroys the lab.

## DUTs

| Target | Containerlab kind | Image | KVM | Default credentials |
| --- | --- | --- | --- | --- |
| `netopeer2` | `linux` | Built locally: Netopeer2 2.8.21 | No | `netconf` / `netconf` |
| `srlinux` | `nokia_srlinux` | `ghcr.io/nokia/srlinux:26.7.2-519` | No | `admin` / `NokiaSrl1!` |
| `ceos` | `arista_ceos` | Set `NETCONF_DUT_IMAGE` to an imported cEOS-lab image | No | `admin` / `admin` |
| `crpd` | `juniper_crpd` | Set `NETCONF_DUT_IMAGE` to a cRPD image | No | `root` / `clab123` |
| `cjunosevolved`, `cjunosevolved-native` | `juniper_cjunosevolved` | Load `cjunosevolved:26.2R1.7-EVO` locally or set `NETCONF_DUT_IMAGE` | Yes | `admin` / `admin@123` |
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
Build vSRX and C8000v images with [srl-labs/vrnetlab](https://github.com/srl-labs/vrnetlab) before
running the tests; the test workflow does not download vendor installation media.

## Run the tests with Containerlab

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

`just inttest` runs both public DUTs. `just inttest/vsrx` runs a configured vSRX.
The runner passes extra arguments to `go test`. By default it runs both suites.

```sh
bash inttest/run.sh netopeer2 -run '^TestRO'
bash inttest/run.sh srlinux -run '^TestRW'
bash inttest/run.sh netopeer2 -run '^TestRWCommit$/^1[.]1$'
```

### cJunos Evolved

Load the [Juniper cJunos Evolved](https://containerlab.dev/manual/kinds/cjunosevolved/)
Docker archive on the x86_64 Linux host running Containerlab. The image starts
its own KVM guest. Allow at least four vCPUs and 8 GiB of available memory.

```sh
docker load -i ~/Downloads/cJunosEvolved-26.2R1.7-EVO.tar.gz
just inttest/cjunosevolved -run '^TestROJunosCommand$'
just inttest/cjunosevolved
just inttest/cjunosevolved-native
```

Both targets use the same image, topology and `junos` flavor. They run in
separate labs with different NETCONF settings on 26.2R1.7-EVO.

| Target | NETCONF configuration | Versions tested |
| --- | --- | --- |
| `cjunosevolved-native` | SSH with native Junos responses | 1.0 |
| `cjunosevolved` | SSH with `rfc-compliant` and `version-1.1` | 1.0 and 1.1 |

The lab boots the BX model with only the management interface. The image
replaces `FXP0ADDR` in the startup config with the assigned address. The
config enables NETCONF over SSH on port 830. Junos Evolved needs both
[`rfc-compliant` and `version-1.1`](https://www.juniper.net/documentation/us/en/software/junos/cli-reference/topics/ref/statement/netconf-edit-system-services.html)
to advertise NETCONF 1.1. The Junos tests run
`show version` over each advertised version. Set
`NETCONF_DUT_IMAGE` to use another tag that supports these settings.

On 26.2R1.7-EVO, `get` returns `database-status-information` even with an
empty subtree filter, and `validate` rejects `running`. The Junos tests check
the empty filter with `get-config` and validate `candidate` instead.

#### Run cJunos on Clabernetes

To run from a workstation without KVM, use a cluster with Clabernetes
(`c9s.run/v1alpha1`), x86 KVM workers and a registry accessible to the cluster.
Install `kubectl` and Mike Farah's `yq` v4 locally. The example assumes the
image is already in your registry.

```sh
NETCONF_C9S_CONTEXT=my-context \
NETCONF_DUT_IMAGE=registry.example.com/netconf/cjunosevolved:26.2R1.7-EVO \
just inttest/cjunosevolved
```

The runner creates a temporary namespace, requests four CPUs and 10 GiB of
memory, and forwards a loopback port to the guest through the image's `socat`.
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
| `-run '^TestRO'` | Hello and close, session pooling, reads and filters, validation of running, error handling, concurrent reads, and Junos `show version` |
| `-run '^TestRW'` | Subscriptions, session termination, locks, candidate edits, commits, rollback, and startup configuration |

RO tests leave configuration unchanged. RW tests open their own sessions.
`TestRWKillSession` terminates a second session opened by the test and verifies
the caller can still read configuration. On Netopeer2, `TestRWCreateSubscription`
also checks the session ID in a session-start notification.

Configuration tests lock candidate and read the original value from running.
They use the Netopeer2 test module's `marker` leaf, SR Linux's system location,
or the cEOS OpenConfig hostname. Tests that commit a change restore the original
value or remove the leaf if it was initially absent.

**Startup tests replace the entire startup configuration.** `TestRWCopyConfig`
copies running to startup. `TestRWDeleteConfig` also deletes startup on Netopeer2.
Both tests restore the original leaf in running and copy running to startup
again. Any previous differences between startup and running are lost. To omit
these two tests, pass `-skip '^TestRW(Copy|Delete)Config$'`.

## GitHub Actions

The `Integration Tests` workflow always runs Netopeer2 and SR Linux, including on
fork PRs. Unit tests remain in `Validate`. To expand the matrix, set repository
variables to images available to the runner:

| Repository variable | Added target |
| --- | --- |
| `NETCONF_CEOS_IMAGE` | `ceos` |
| `NETCONF_CRPD_IMAGE` | `crpd` |
| `NETCONF_CJUNOSEVOLVED_IMAGE` | `cjunosevolved` and `cjunosevolved-native` |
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
| `NETCONF_DUT_FLAVOR` | `junos` enables native Junos tests for each advertised NETCONF version. `netopeer2`, `srlinux`, and `eos` select the corresponding datastore fixture |
| `NETCONF_DUT_READY_TIMEOUT` | Positive Go duration; default 5m directly, 10m for lab boot |
| `NETCONF_DUT_RPC_TIMEOUT` | Positive Go duration; default 30s for connection, RPC, and cleanup |
| `NETCONF_DUT_DEBUG` | `1` logs NETCONF wire traffic |

The suite requires the `inttest` build tag. Missing connection settings fail
explicitly. Both NETCONF 1.0 and 1.1 are exercised by advertising one base version
at a time. Unsupported versions and optional capabilities are explicitly skipped.
All connections, requests, and cleanup have deadlines. The process timeout is a
final guard. This suite does not cover TLS.
