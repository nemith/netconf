---
title: Transports
description: Use SSH, TLS, or a custom message transport beneath a NETCONF session.
---

## SSH

`transport/ssh.Dial(ctx, network, addr, config)` opens an SSH connection and a
session channel requesting the `netconf` subsystem. Closing the transport also
closes the SSH connection it created. See the [quick start](quick-start.md) for
a complete example with host-key verification.

An existing `*ssh.Client` can open a NETCONF transport with
`transport/ssh.NewTransport(client)`. That transport owns its channel; the caller
still owns the shared SSH client. Each channel gets its own NETCONF hello
exchange and server-side session.

Shared SSH clients avoid repeated authentication but share the underlying
connection and its failures. Device support and limits for multiple NETCONF
channels vary. A [pool](pool.md) counts NETCONF sessions; its transport factory
decides how SSH connections are created. The existing-client `NewTransport`
function has no context argument, so a pool factory using it must provide its
own strategy for cancellation and replacing a failed shared client.

## TLS

Import the standard and NETCONF TLS packages under distinct names:

```go
import (
	"crypto/tls"
	nctls "nemith.io/netconf/transport/tls"
)
```

With a trusted server CA in `roots` and the client's certificate in `cert`:

```go
config := &tls.Config{
	ServerName:   "router.example.com",
	RootCAs:      roots,
	Certificates: []tls.Certificate{cert},
	MinVersion:   tls.VersionTLS12,
}
tr, err := nctls.Dial(ctx, "tcp", "router.example.com:6513", config)
if err != nil {
	return err
}
s, err := netconf.NewSessionContext(ctx, tr)
if err != nil {
	return err
}
```

The device must support NETCONF over TLS and map your client certificate to an
authorized user. `Dial` performs the TLS handshake before returning. To wrap an
existing, handshaken `*tls.Conn`, use `nctls.NewTransport(conn)`; closing the
transport closes that connection.

## Custom transports

Implement `transport.Transport` to supply complete, framed messages:

```go
type Transport interface {
	MsgReader() (io.ReadCloser, error)
	MsgWriter() (io.WriteCloser, error)
	Close() error
}
```

Closing a message writer finishes its framing. Closing a message reader releases
it for the next message. `transport.Framer` supplies NETCONF framing for byte
streams. A transport exposing `Upgrade()` can switch to chunked framing when
both peers advertise NETCONF 1.1.

Call Home is not implemented by this library yet.
