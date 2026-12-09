---
title: Call Home
description: Accept device-initiated NETCONF connections with a Go listener and the existing transport APIs.
---

Use Call Home when a device should initiate the connection to your application,
for example when the device sits behind NAT or cannot accept inbound management
connections.

[RFC 8071 — NETCONF Call Home and RESTCONF Call Home](https://www.rfc-editor.org/rfc/rfc8071.html)
reverses who opens the TCP connection. The device is still the NETCONF and SSH/TLS
server; your application is still their client.

| Layer | Device | Your application |
| --- | --- | --- |
| TCP | Connects | Listens and accepts |
| SSH or TLS | Server handshake | Client handshake |
| NETCONF | Receives RPCs, sends replies/events | Sends RPCs, receives replies/events |

## Why is there no nemith.io/netconf/callhome?

Use a normal Go listener so your application controls which devices connect and
what happens to their sessions. Once a connection is accepted, the existing SSH
and TLS transport constructors provide the rest of the NETCONF path.

A separate package would still need your listener, device identity mapping,
credentials, connection limits, shutdown policy, and session handler. Keeping
those decisions in the application avoids introducing a second listener API.

## Accept an SSH connection

Use `net.Listen` and `Accept` to receive incoming TCP connections, then start an
SSH **client** handshake with `ssh.NewClientConn`. NETCONF over SSH Call Home
uses port 4334 by default.

This example accepts one expected device. Set `NETCONF_DEVICE_HOST_KEY` to a
trusted OpenSSH-format public host-key file, plus `NETCONF_USER` and
`NETCONF_PASSWORD` for that device.

```go title="main.go"
package main

import (
	"context"
	"errors"
	"log"
	"net"
	"os"
	"time"

	"golang.org/x/crypto/ssh"
	"nemith.io/netconf"
	"nemith.io/netconf/rpc"
	ncssh "nemith.io/netconf/transport/ssh"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	keyData, err := os.ReadFile(os.Getenv("NETCONF_DEVICE_HOST_KEY"))
	if err != nil {
		return err
	}
	deviceHostKey, _, _, _, err := ssh.ParseAuthorizedKey(keyData)
	if err != nil {
		return err
	}

	listener, err := net.Listen("tcp", ":4334")
	if err != nil {
		return err
	}
	defer listener.Close()

	verifyHostKey := ssh.FixedHostKey(deviceHostKey)
	config := &ssh.ClientConfig{
		User: os.Getenv("NETCONF_USER"),
		Auth: []ssh.AuthMethod{ssh.Password(os.Getenv("NETCONF_PASSWORD"))},
		HostKeyCallback: func(hostname string, remote net.Addr, key ssh.PublicKey) error {
			// Authorize the presented key against your trusted device inventory.
			// This example accepts only the expected device's pinned host key.
			return verifyHostKey(hostname, remote, key)
		},
	}
	for {
		conn, err := listener.Accept()
		if err != nil {
			return err
		}
		// Apply your source-IP allowlist here, before starting SSH.
		// if !authorizedSource(conn.RemoteAddr()) {
		// 	_ = conn.Close()
		// 	continue
		// }
		go func() {
			if err := handleSSH(conn, config); err != nil {
				log.Printf("Call Home from %s: %v", conn.RemoteAddr(), err)
			}
		}()
	}
}

func handleSSH(conn net.Conn, config *ssh.ClientConfig) (err error) {
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return err
	}
	sshConn, channels, requests, err := ssh.NewClientConn(conn, conn.RemoteAddr().String(), config)
	if err != nil {
		return err
	}
	client := ssh.NewClient(sshConn, channels, requests)
	defer client.Close()
	tr, err := ncssh.NewTransport(client)
	if err != nil {
		return err
	}
	s, err := netconf.NewSession(tr)
	if err != nil {
		return err
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err = errors.Join(err, s.Close(ctx))
	}()
	if err := conn.SetDeadline(time.Time{}); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	data, err := (rpc.GetConfig{Source: rpc.Running}).Call(ctx, s)
	if err != nil {
		return err
	}
	log.Printf("session %d configuration: %s", s.SessionID(), data)
	return nil
}
```

`authorizedSource` is a placeholder for your application's IP authorization
policy. Implement it and enable the commented block to reject disallowed peers
before SSH authentication. IP authorization is an additional check; the host-key
callback must still validate the device's identity.

The socket deadline bounds SSH authentication, opening the NETCONF subsystem,
and the hello exchange. Clear it after establishment so it does not become a
deadline for the entire connection. This handler reads configuration and closes
the session; replace that operation with your application's work.

`ncssh.NewTransport` owns only the NETCONF channel. The handler also closes the
SSH client and accepted socket because it created them. In a long-running
service, close the listener on shutdown, bound concurrent handlers, and track
active sessions until their work finishes.

## Identify the device

Validate the presented host key or certificate to identify the device calling
home. An incoming source address or ephemeral port is not a reliable device
identity, particularly behind NAT. Only use credentials associated with the
validated device. See [RFC 8071, section 3.1](https://www.rfc-editor.org/rfc/rfc8071.html#section-3.1).

The SSH example pins one host key. For multiple devices, supply a host-key
callback backed by your trusted inventory and select the corresponding
authentication credentials. Do not learn trust from the same unverified
incoming connection.

## TLS connections

Use `tls.Client` on an accepted TCP connection to perform the client side of a
TLS Call Home handshake. NETCONF over TLS Call Home uses port 4335 by default;
`tls.Listen` would start the wrong TLS role.

With `conn` accepted from your listener and `config` containing the expected
device identity, trust roots, and matching client credentials:

```go
tlsConn := tls.Client(conn, config)
if err := tlsConn.HandshakeContext(ctx); err != nil {
	_ = tlsConn.Close()
	return err
}
s, err := netconf.NewSessionContext(ctx, nctls.NewTransport(tlsConn))
if err != nil {
	return err
}
```

Here `tls` is `crypto/tls` and `nctls` is `nemith.io/netconf/transport/tls`.
The session owns the TLS connection; close the session when finished.

[RFC 8071](https://www.rfc-editor.org/rfc/rfc8071.html)'s TLS profile also requires [RFC 6520](https://www.rfc-editor.org/rfc/rfc6520.html) heartbeat support, which Go's
`crypto/tls` does not implement. The snippet shows connection composition, not
full compliance with that TLS profile.
