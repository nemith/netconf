---
title: Development and testing
description: Run unit tests, compare benchmarks, and exercise real NETCONF devices.
---

## Unit tests

From the repository root:

```sh
go test -race ./...
golangci-lint run --timeout 3m ./...
```

Use the race detector for session and pool lifecycle changes. Deterministic unit
tests cover cancellation, retries, idle expiry, and concurrent shutdown without
depending on a device's timing.

## Benchmarks

```sh
go test -run '^$' -bench . -benchmem -count=10 ./... > before.txt
# Make the change, then repeat on the same machine.
go test -run '^$' -bench . -benchmem -count=10 ./... > after.txt
benchstat before.txt after.txt
```

Install `benchstat` from `golang.org/x/perf/cmd/benchstat` if needed. Report its
output with the machine, Go version, and benchmark command. Compare latency,
bytes allocated, and allocation counts; an improvement in one may cost another.

## DUT integration

The integration suite exercises real NETCONF servers over SSH with both 1.0 and
1.1 framing. It includes read operations, RPC errors, concurrent replies, and
pooled session reuse and replacement.

On a Linux Docker host with the required lab tools:

```sh
bash inttest/run.sh netopeer2
bash inttest/run.sh srlinux
```

Run only the pool lifecycle tests:

```sh
bash inttest/run.sh netopeer2 -run 'TestSSH/1[.][01]/Pool$'
```

The runner creates a disposable DUT and cleans it up afterward. See the
[integration README](https://github.com/nemith/netconf/blob/main/inttest/README.md)
for Containerlab requirements, existing-device settings, vendor images, and
diagnostics. Compiling integration tests does not count as a live DUT run.

## Documentation

```sh
cd website
npm ci
npm start
```

`npm run build` produces the static site in `website/build` and checks internal
links. `npm run serve` previews that production build. The site lives under
`/netconf/`, matching the Go module's URL.
