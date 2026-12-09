---
title: Session lifecycle
description: Understand establishment contexts, transport ownership, and graceful shutdown.
---

## Establishment

Create a transport first, then pass it to `netconf.NewSessionContext(ctx, tr,
opts...)`. The constructor exchanges hellos, records the server's capabilities
and session ID, negotiates framing, and starts reply processing.

**The constructor's context controls session establishment only.** Canceling it
after successful construction does not close the session.

| Operation | What its context controls |
| --- | --- |
| SSH or TLS `Dial` | Connection and transport setup |
| `NewSessionContext` | NETCONF session establishment |
| `Call` / `Do` | That individual request |
| `pool.Acquire` | Waiting for capacity, transport setup, hello exchange, and acquisition retries |
| `Close` | Graceful shutdown; cancellation interrupts it by closing the transport |

`NewSession(tr, opts...)` remains available and uses a background context for
establishment. `WithHelloTimeout` defaults to 30 seconds and applies alongside
the constructor context; whichever deadline arrives first ends setup. A zero
hello timeout disables that additional limit.

## Ownership

The session owns its transport and closes it on setup failure or session
shutdown. A successful `Do` transfers responsibility for consuming or closing
the returned message to the caller. `Call` handles that responsibility itself.

`SessionID()` returns the ID assigned by the server. Use `ServerCaps()` to inspect
negotiated server capabilities and `ClientCaps()` to inspect the capabilities
advertised by the client.

## Shutdown

Give cleanup a fresh context so an expired request deadline does not prevent a
graceful `<close-session>` exchange:

```go
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()
if err := s.Close(ctx); err != nil {
	log.Printf("close session: %v", err)
}
```

`Done()` closes when the session stops accepting requests. It is a shutdown
signal, not a guarantee that all cleanup has finished. Closing a session ends
its connection-bound state, including subscriptions and locks.
