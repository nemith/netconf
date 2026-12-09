---
title: Notifications
description: Register a notification handler and subscribe on a dedicated NETCONF session.
---

Use notifications to receive device events without polling. Register a handler
when constructing a session, then create a subscription on that same session.

## Function handlers

Use `WithNotifHandlerFunc` for a callback that processes incoming notifications:

```go
s, err := netconf.NewSessionContext(ctx, tr,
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

`Message.Decode` decodes the XML and closes the message, including on failure.

## Handler types

Use `WithNotifHandler` when notification processing belongs to a reusable type
with its own dependencies or state. Implement `netconf.NotifHandler`:

```go
type NotifHandler interface {
	HandleNotification(context.Context, *netconf.Message)
}
```

For example, a handler with an application-provided `*slog.Logger`:

```go
type notificationLogger struct {
	logger *slog.Logger
}

func (h *notificationLogger) HandleNotification(ctx context.Context, msg *netconf.Message) {
	var notification netconf.Notification
	if err := msg.Decode(&notification); err != nil {
		h.logger.ErrorContext(ctx, "decode notification", "error", err)
		return
	}
	h.logger.InfoContext(ctx, "notification", "event_time", notification.EventTime)
}
```

Register it when creating the session:

```go
handler := &notificationLogger{
	logger: slog.Default(),
}
s, err := netconf.NewSessionContext(ctx, tr, netconf.WithNotifHandler(handler))
if err != nil {
	return err
}
```

## Adapting an existing function

Use `netconf.NotifHandlerFunc` to pass an existing function where a
`netconf.NotifHandler` interface is required. For a function named
`handleNotification` with signature `func(context.Context, *netconf.Message)`:

```go
handler := netconf.NotifHandlerFunc(handleNotification)
s, err := netconf.NewSessionContext(ctx, tr, netconf.WithNotifHandler(handler))
if err != nil {
	return err
}
```

`WithNotifHandlerFunc(handleNotification)` performs the same adaptation for
session configuration.

## Reading event content

Decode into your own type to read the event payload as well as its timestamp:

```go
var notification struct {
	netconf.Notification
	LinkDown *struct {
		Interface string `xml:"interface"`
	} `xml:"urn:example:events link-down"`
}
if err := msg.Decode(&notification); err != nil {
	log.Printf("decode notification: %v", err)
	return
}
if notification.LinkDown == nil {
	return
}
log.Printf("interface %s went down at %s",
	notification.LinkDown.Interface, notification.EventTime)
```

Replace the example namespace and fields with those defined by your device's
event model. For custom XML parsing, `Message` implements `io.ReadCloser`: read
it directly and call `Close` when finished. Decoding only `netconf.Notification`
extracts the envelope timestamp and ignores event-specific fields.

## Creating a subscription

Use `rpc.CreateSubscription.Call` to ask the device to send events to your
registered handler:

```go
ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()
if err := (&rpc.CreateSubscription{}).Call(ctx, s); err != nil {
	return err
}
```

`CreateSubscription` supports:

- `Stream`: choose an event stream; empty selects the default NETCONF stream.
- `Filter`: select which events to receive.
- `StartTime`: request historical replay when the server supports it.
- `StopTime`: end the subscription at a specified time; requires `StartTime` and
  cannot precede it.

Keep the session open while receiving events and close it when finished.

## Handler execution

Consume or close each message promptly so the session can process subsequent
notifications and RPC replies. Handlers run in their own goroutines; after a
message is closed, the next handler may run while the previous one continues
application work. Synchronize shared mutable state.

The handler's context is canceled when the session shuts down. Handlers do not
return errors: log or otherwise handle decoding and processing failures within
the handler. If a handler returns without closing its message, the session
closes it, but explicitly decoding or closing it releases the input stream sooner.

Use a dedicated session for subscriptions. The experimental pool does not manage
subscription restoration, notification replay, or reconnecting consumers. Do not
return a subscribed session to a pool for unrelated callers to reuse.
