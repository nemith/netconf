---
slug: /
title: NETCONF for Go
description: Manage network devices with typed RPCs, streaming XML, and reusable NETCONF sessions in Go.
---

`nemith.io/netconf` is a Go client for the NETCONF network management protocol.
Connect over SSH or TLS, work with typed operations, or read reply XML using your
own parser.

```sh
go get nemith.io/netconf
```

Start with the [SSH quick start](quick-start.md), then choose the level of control
you need:

| API | Use it for |
| --- | --- |
| `rpc.GetConfig{…}.Call(ctx, s)` | Typed operations with NETCONF error checking |
| `s.Call(ctx, op, &reply)` | Custom operations and Go XML types |
| `s.Do(ctx, netconf.NewRPC(op))` | Streaming replies and your own XML parser |
| `pool.New(newTransport, …)` | Reusing sessions to one device; experimental |

## How the pieces fit

A **transport** provides framed messages over SSH, TLS, or your own connection.
A **session** exchanges hellos, negotiates NETCONF 1.0 or 1.1 framing, and routes
replies and notifications. The **rpc** package supplies typed operations on top
of the session's `Call` API.

The [experimental pool](pool.md) manages session acquisition and reuse. Stateful
operations stay on one acquired session, and RPCs are never automatically replayed.

## Guides

- [Quick start](quick-start.md): connect and read the running configuration.
- [RPCs and XML](rpcs.md): typed calls, custom operations, raw replies, and errors.
- [Session lifecycle](lifecycle.md): establishment, deadlines, ownership, and shutdown.
- [Transports](transports.md): SSH connections, shared SSH clients, TLS, and custom transports.
- [Notifications](notifications.md): subscribe and consume event messages.
- [Session pooling](pool.md): acquisition, retries, idle expiry, and release.
- [Development](development.md): tests, benchmarks, and DUT integration.

## Compatibility

The latest two Go versions are supported; this checkout requires Go 1.26 or later.
The library is pre-1.0, so API changes may occur before stabilization. The `pool`
package is explicitly experimental and may change incompatibly.

These guides follow the source in this branch. New APIs may require an unreleased
revision until the next tagged release. See the
[Go reference](https://pkg.go.dev/nemith.io/netconf) for published package documentation
and [releases](https://github.com/nemith/netconf/releases) for version history.

NETCONF over SSH and TLS, event notifications, and with-defaults are implemented.
Call Home is planned.
