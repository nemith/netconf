# TODO
- [X] Upgrade transport based on versions (1.0->1.1 upgrade to chunked)
- [X] Cleanup request/response API (Session.Do, session.Call?)
- [X] Convert rpc errors to go errors
- [X] shutdown / close
- [X] all RFC6241 operations (methods + op structs?)
- [X] unit tests (>80% coverage?)
  - [X] operations
  - [X] server close, shutdown, etc
- [X] More linting
  - [X] renable errcheck
  - [X] errorlint
- [X] filter support
- [X] TLS support
- [X] Notification handler support
- [X] Capability query API
- [X] github actions (CI)

### Future
- [ ] benchmark against juniper/netconf / scrapligo
- [ ] Pool/SessionManager for automatic reconnects, retries, etc.
- [ ] nccurl command to issue rpc requests from the cli
- [X] More RFC support 
  - [X] Partial Lock
  - [X] with-defaults

### Session lifecycle

- [ ] Revisit `Done()` when designing a subscription API. A subscriber waiting
  for events needs to notice a disconnect even if it never sends another RPC.
  Keep `Done()` available for that use and for existing callers.

For ordinary RPCs, handle the error from `Call` or `Do` directly. Use
`Session.Err()` when deciding whether to reuse a session, as the pool does
on checkout and release. A rejected RPC can leave the session usable.
A nil result is a snapshot, so the next RPC can still fail.

Following [http.ClientConn.Err](https://pkg.go.dev/net/http#ClientConn.Err),
every terminal state has an error, including `ErrClosed` after a normal close.
The first cause is available when `Done()` closes and stays fixed. Check
`Close(ctx)` itself for cleanup errors, since cleanup can finish later.

We can defer adding `Wait()` or a disconnect callback. Callers that need
to block can already wait on `Done()` and then inspect `Err()`. Callers
that only need a health check can avoid channels entirely.
