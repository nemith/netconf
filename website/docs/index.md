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

Start with the [SSH quick start](quick-start.md).

## How the pieces fit

A **transport** provides framed messages over SSH, TLS, or your own connection.
A **session** exchanges hellos, negotiates NETCONF 1.0 or 1.1 framing, and routes
replies and notifications. The **rpc** package supplies typed operations on top
of the session's `Call` API.

The [experimental pool](pool.md) manages session acquisition and reuse. Stateful
operations stay on one acquired session, and RPCs are never automatically replayed.

## Compatibility

| Standard | Support |
| --- | --- |
| [RFC 6241 — NETCONF](https://www.rfc-editor.org/rfc/rfc6241.html) | ✅ Supported |
| [RFC 6242 — NETCONF over SSH](https://www.rfc-editor.org/rfc/rfc6242.html) | ✅ Supported |
| [RFC 7589 — NETCONF over TLS](https://www.rfc-editor.org/rfc/rfc7589.html) | ✅ Supported |
| [RFC 5277 — Event notifications](https://www.rfc-editor.org/rfc/rfc5277.html) | ✅ Supported |
| [RFC 5717 — Partial locking](https://www.rfc-editor.org/rfc/rfc5717.html) | ✅ Supported |
| [RFC 6243 — With-defaults](https://www.rfc-editor.org/rfc/rfc6243.html) | ✅ Supported |
| [RFC 8071 — Call Home](https://www.rfc-editor.org/rfc/rfc8071.html) | 💡 Planned |
| [RFC 4743 — NETCONF over SOAP](https://www.rfc-editor.org/rfc/rfc4743.html) | ❌ Not planned |
| [RFC 4744 — NETCONF over BEEP](https://www.rfc-editor.org/rfc/rfc4744.html) | ❌ Not planned |

Optional operations and capabilities depend on the device. Inspect the server's
advertised capabilities before using features such as candidate configuration,
confirmed commits, XPath filtering, or notification replay.
