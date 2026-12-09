---
title: Notifications
description: Register a notification handler and subscribe on a dedicated NETCONF session.
---

Register a handler when constructing a session, then create the subscription on
that same session. The example below assumes an established transport `tr` and
an establishment context `setupCtx`:

```go
s, err := netconf.NewSessionContext(setupCtx, tr,
	netconf.WithNotifHandlerFunc(func(ctx context.Context, msg *netconf.Message) {
		var notification netconf.Notification
		if err := msg.Decode(&notification); err != nil {
			log.Printf("decode notification: %v", err)
			return
		}
		log.Printf("notification at %s", notification.EventTime)
	}),
)
if err != nil {
	return err
}
```

`Message.Decode` closes the message. To inspect vendor event content, decode into
your own type embedding `netconf.Notification`, or parse the message yourself
and close it when finished.

Give the subscription request its own deadline:

```go
ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()
if err := (&rpc.CreateSubscription{}).Call(ctx, s); err != nil {
	return err
}
```

Keep the session open to receive events and close it with a fresh shutdown
context when finished. The handler runs asynchronously, but an unconsumed
message prevents the session from advancing its input stream. Consume or close
the message promptly before doing slower application work.

`CreateSubscription` accepts a stream, filter, and optional start/stop times for
servers supporting historical replay. A stop time requires a start time.

Use a dedicated session for subscriptions. The experimental pool does not manage
subscription restoration, notification replay, or reconnecting consumers. Do not
return a subscribed session to a pool for unrelated callers to reuse.
