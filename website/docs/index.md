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

```mermaid
flowchart TB
    operations["rpc<br/>Typed operations"]

    subgraph pooling["pool.Pool — optional"]
        acquired["pool.Session<br/>Exclusive acquisition"]

        subgraph session["netconf.Session"]
            messages["Hello exchange · RPC routing · Notifications"]

            subgraph transport["SSH or TLS transport · implements transport.Transport"]
                framing["transport.Framer<br/>NETCONF 1.0 / 1.1 framing"]
                connection["SSH channel or TLS connection"]
                framing --> connection
            end

            messages --> framing
        end

        acquired --> messages
    end

    operations -->|Call| acquired
    operations -->|Call directly| messages
    connection --> device["NETCONF server"]
```

Nested boxes show ownership. A pool can own multiple sessions; one is shown.
Sessions can also be used directly without a pool.

### Packages

- **[`netconf`](https://pkg.go.dev/nemith.io/netconf)** — Sessions, XML envelopes,
  reply routing, and notification delivery.
- **[`rpc`](https://pkg.go.dev/nemith.io/netconf/rpc)** — Typed operations, filters,
  and NETCONF error checking through `Call`.
- **[`transport`](https://pkg.go.dev/nemith.io/netconf/transport)** — The message
  transport interface and NETCONF 1.0/1.1 framing.
- **[`transport/ssh`](https://pkg.go.dev/nemith.io/netconf/transport/ssh)** — SSH
  connections and NETCONF subsystem channels.
- **[`transport/tls`](https://pkg.go.dev/nemith.io/netconf/transport/tls)** — TLS
  connections carrying NETCONF messages.
- **[`pool`](pool.md)** — Experimental session acquisition, reuse, setup retries,
  and idle expiry. RPCs are never automatically replayed.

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
