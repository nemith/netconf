---
title: Session pooling
description: Reuse NETCONF sessions with explicit acquisition, configurable setup retries, and idle expiry.
---

:::caution Experimental API
The `pool` package may change incompatibly in future releases.
:::

A pool manages reusable NETCONF sessions for **one device and authentication
context**. It opens sessions lazily and never automatically replays RPCs.

## Create a pool

The transport factory is required. This example assumes `config` is an
`*ssh.ClientConfig` with host-key verification and authentication configured:

```go
p := pool.New(func(ctx context.Context) (transport.Transport, error) {
	return ncssh.Dial(ctx, "tcp", "router.example.com:830", config)
},
	pool.WithMaxSessions(4),
	pool.WithIdleTimeout(5*time.Minute),
	pool.WithAcquireRetry(func(attempt int, err error) (time.Duration, bool) {
		return time.Duration(attempt) * time.Second, attempt < 3
	}),
)
```

Import `nemith.io/netconf/pool`, `nemith.io/netconf/transport`, and
`nemith.io/netconf/transport/ssh` (aliased to `ncssh`) alongside `context` and
`time`. Construction performs no network I/O. The factory must honor context
cancellation and return a fresh transport on each successful call; the pool
takes ownership of that transport.

| Option | Default | Behavior |
| --- | --- | --- |
| `WithMaxSessions(n)` | 1 | Limits concurrent sessions; acquisitions wait when full |
| `WithIdleTimeout(d)` | Disabled | Closes sessions left unused after release |
| `WithAcquireRetry(policy)` | Disabled | Retries transport creation and hello failures |
| `WithSessionOptions(opts...)` | Session defaults | Configures newly established sessions |

A nil factory, nonpositive session limit, negative idle timeout, or nil retry
policy panics. Retry attempts start at 1 for the first failure. The example
allows up to three attempts, waiting one second and then two seconds. A negative
retry delay panics. Policies can run concurrently and should return promptly.

## One operation

For an operation independent of prior session state, use a typed RPC directly
with the pool:

```go
ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()
data, err := (rpc.GetConfig{Source: rpc.Running}).Call(ctx, p)
```

`Pool.Call` acquires a session, performs the request, and releases it. That
context covers both acquisition and the call.

## Acquire a session

Use an explicit acquisition for multiple operations that must use the same
NETCONF session:

```go
s, err := p.Acquire(ctx)
if err != nil {
	return err
}
defer s.Release()

log.Printf("NETCONF session %d", s.SessionID())
data, err := (rpc.GetConfig{Source: rpc.Running}).Call(ctx, s)
```

`Acquire` bounds capacity waits, transport creation, hello exchange, and retry
delays with its context. Canceling that context after acquisition does not close
the session. Give subsequent RPCs their own contexts as needed.

`Release` returns a session for reuse and makes that wrapper unusable for further
RPCs. `Close(ctx)` closes the underlying session permanently instead. Both are
idempotent; `Close` after `Release` does not close a session someone else may have
acquired. `SessionID()` remains readable after either operation.

Before release, close any raw reply obtained through `Do` and finish all
session-specific work, including releasing locks. Idle expiry never affects an
acquired session.

## Failures and shutdown

NETCONF RPC errors leave a session reusable. Transport, cancellation, and decoding
errors from a call cause the acquired session to be discarded on release.
Subsequent acquisitions replace unusable sessions. A held `pool.Session` never
silently reconnects.

Acquisition retries do not replay RPCs, restore locks, or recreate subscriptions.
Notifications and Call Home are outside the pool's current scope.

Close the pool with a fresh deadline when finished. This also closes sessions
that are still acquired:

```go
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()
if err := p.Close(ctx); err != nil {
	log.Printf("close pool: %v", err)
}
```
