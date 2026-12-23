---
title: Transports
description: Connect NETCONF sessions over SSH, TLS, or an existing connection.
---

## What is a transport?

Use a transport to carry NETCONF messages over a connection. It handles message
boundaries and connection I/O; the session above it handles hello negotiation,
RPC replies, and notifications.

The `nemith.io/netconf/transport` package defines the interface:

```go
type Transport interface {
	MsgReader() (io.ReadCloser, error)
	MsgWriter() (io.WriteCloser, error)
	Close() error
}
```

SSH and TLS implementations include NETCONF 1.0 end-marker and 1.1 chunked framing.
Pass a transport to `netconf.NewSessionContext` to establish a session. The
session then owns the transport, including closing it if establishment fails.

For device-initiated connections, see [Call Home](call-home.md).

## nemith.io/netconf/transport/ssh

Use this package to communicate with a device's NETCONF SSH subsystem, either
through a new SSH connection or a client your application already owns.

### Dial a new connection

Use `Dial` when the NETCONF session should own a dedicated SSH connection.

```go
import (
	"context"

	"golang.org/x/crypto/ssh"
	"nemith.io/netconf"
	ncssh "nemith.io/netconf/transport/ssh"
)

func dialSSH(ctx context.Context, addr string, config *ssh.ClientConfig) (*netconf.Session, error) {
	tr, err := ncssh.Dial(ctx, "tcp", addr, config)
	if err != nil {
		return nil, err
	}
	return netconf.NewSessionContext(ctx, tr)
}
```

Pass a device address such as `router.example.com:830` and an SSH configuration
with authentication and host-key verification. The [SSH Quick Start](quick-start.md)
shows that configuration using `~/.ssh/known_hosts`.

`Dial` opens the connection, creates an SSH session channel, and requests the
`netconf` subsystem. Closing the NETCONF session closes both its channel and the
SSH connection.

### Use an existing connection

Use `NewTransport` to open a NETCONF channel on an authenticated `*ssh.Client`
without repeating SSH connection setup and authentication.

```go
import (
	"context"

	"golang.org/x/crypto/ssh"
	"nemith.io/netconf"
	ncssh "nemith.io/netconf/transport/ssh"
)

func sessionFromSSH(ctx context.Context, client *ssh.Client) (*netconf.Session, error) {
	tr, err := ncssh.NewTransport(client)
	if err != nil {
		return nil, err
	}
	return netconf.NewSessionContext(ctx, tr)
}
```

Closing this NETCONF session closes only its SSH channel. The caller remains
responsible for closing the shared `*ssh.Client`. Each NETCONF channel has its
own hello exchange and server-side session, but shares the SSH connection's
failures. Device support for multiple channels varies.

`NewTransport` does not accept a context: the context in this example bounds the
NETCONF hello exchange, not opening the SSH channel.

## nemith.io/netconf/transport/tls

Use this package for devices that expose NETCONF over TLS and authenticate
clients with certificates.

### Dial a new connection

Use `Dial` to open the connection and complete its TLS handshake before starting
NETCONF.

```go
import (
	"context"
	"crypto/tls"

	"nemith.io/netconf"
	nctls "nemith.io/netconf/transport/tls"
)

func dialTLS(ctx context.Context, addr string, config *tls.Config) (*netconf.Session, error) {
	tr, err := nctls.Dial(ctx, "tcp", addr, config)
	if err != nil {
		return nil, err
	}
	return netconf.NewSessionContext(ctx, tr)
}
```

Pass a device address such as `router.example.com:6513`. The server's certificate
must match that host, or `tls.Config.ServerName` if you set it. Configure `RootCAs`
for the trusted server CA, and `Certificates` with your client certificate. The device must map
that certificate to an authorized user. Closing the session closes the TLS
connection.

### Use an existing connection

Use `NewTransport` when your application already has a `*tls.Conn` dedicated to
NETCONF.

```go
import (
	"context"
	"crypto/tls"

	"nemith.io/netconf"
	nctls "nemith.io/netconf/transport/tls"
)

func sessionFromTLS(ctx context.Context, conn *tls.Conn) (*netconf.Session, error) {
	if err := conn.HandshakeContext(ctx); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return netconf.NewSessionContext(ctx, nctls.NewTransport(conn))
}
```

`HandshakeContext` returns immediately if the TLS handshake has already
completed. The resulting NETCONF session owns the TLS connection and closes it
on shutdown. Do not use that connection for other protocol traffic.

## Custom transports

Implement `transport.Transport` to integrate another connection type with the
session's RPC and notification handling.

Closing a message writer finishes its framing. Closing a message reader releases
it for the next message. `transport.Framer` supplies NETCONF framing for byte
streams. A transport exposing `Upgrade()` can switch to chunked framing when
both peers advertise NETCONF 1.1.

Close each session returned by the examples with `Session.Close(ctx)` when
finished; that also closes its transport according to the ownership rules above.
