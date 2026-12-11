---
title: Notifications
description: Subscribe to NETCONF event streams and understand dynamic subscriptions and YANG Push.
---

Use notifications to receive device events or datastore updates without polling.
Choose the subscription mechanism supported by your device:

| Mechanism | Use it for | Library support |
| --- | --- | --- |
| [RFC 5277](https://www.rfc-editor.org/rfc/rfc5277.html) | Event streams and historical replay | `rpc.CreateSubscription` |
| [RFC 8639](https://www.rfc-editor.org/rfc/rfc8639.html) / [RFC 8640](https://www.rfc-editor.org/rfc/rfc8640.html) | Multiple independently managed subscriptions over NETCONF | Custom RPCs; no typed subscription API |
| [RFC 8641](https://www.rfc-editor.org/rfc/rfc8641.html) | Periodic or on-change datastore updates (YANG Push) | Custom RPCs and payload decoding; no typed YANG Push API |

## Receiving notifications

Register a handler before subscribing so it can consume incoming events:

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

`netconf.Notification` decodes the envelope timestamp. Embed it in your own type
to decode event-specific fields. `Message.Decode` closes the message; custom
parsers must call `Message.Close` after reading. Consume messages promptly so
subsequent notifications and RPC replies can be processed.

For a reusable handler type, implement
`HandleNotification(context.Context, *netconf.Message)` and register it with
`WithNotifHandler`. `NotifHandlerFunc` adapts a function to that interface.

## [RFC 5277](https://www.rfc-editor.org/rfc/rfc5277.html) — NETCONF Event Notifications

Use classic subscriptions for device event streams, with optional replay of
retained events. [RFC 5277](https://www.rfc-editor.org/rfc/rfc5277.html) defines
`create-subscription`, exposed as `rpc.CreateSubscription`.

### Live events

Subscribe without a start time to receive new events from the default `NETCONF`
stream:

```go
if err := (&rpc.CreateSubscription{}).Call(ctx, s); err != nil {
	return err
}
```

Set `Stream` to select another advertised stream and `Filter` to select events
within it. This model permits one subscription per session. Other RPCs during
the subscription require the server's `:interleave` capability.

### Historical replay

Set `StartTime` to recover retained events before continuing with live events:

```go
start := time.Now().Add(-time.Hour)
subscription := &rpc.CreateSubscription{
	StartTime: &start,
}
if err := subscription.Call(ctx, s); err != nil {
	return err
}
```

Replay requires support from the selected stream. `replayComplete` marks the
end of replay; without `StopTime`, live delivery continues. Set `StopTime` to
bound delivery; it requires a start time and must be later than it.
`notificationComplete` signals completion. Decode these event payloads in your
handler if you need to track progress.

[RFC 5277](https://www.rfc-editor.org/rfc/rfc5277.html) has no modify or delete subscription RPC. Closing the session ends its
subscription.

## [RFC 8639](https://www.rfc-editor.org/rfc/rfc8639.html) / [RFC 8640](https://www.rfc-editor.org/rfc/rfc8640.html) — Dynamic subscriptions

Use dynamic subscriptions when you need multiple subscriptions on one session
or want to modify and terminate them individually.

[RFC 8639 — Subscription to YANG Notifications](https://www.rfc-editor.org/rfc/rfc8639.html)
introduces subscription IDs and four RPCs:

- `establish-subscription`: create a subscription and receive its ID.
- `modify-subscription`: change an existing subscription's selection or delivery parameters.
- `delete-subscription`: end a subscription belonging to the subscriber's session.
- `kill-subscription`: administratively terminate a dynamic subscription, including one on another session.

[RFC 8639](https://www.rfc-editor.org/rfc/rfc8639.html) also defines **configured subscriptions**, created through device
configuration instead of these RPCs. Their lifetime follows the configuration,
and they can persist across disconnections or reboots. The library does not
manage them.

[RFC 8640 — Dynamic Subscription to YANG Events and Datastores over NETCONF](https://www.rfc-editor.org/rfc/rfc8640.html)
binds dynamic subscriptions to NETCONF. Notifications arrive on the establishing
session, and its dynamic subscriptions end when that session ends. Do not mix
[RFC 5277](https://www.rfc-editor.org/rfc/rfc5277.html) `create-subscription` and [RFC 8640](https://www.rfc-editor.org/rfc/rfc8640.html) dynamic subscriptions on the same
NETCONF session.

### Sending a custom subscription RPC

Use `Session.Call` with your own XML when the server supports dynamic
subscriptions. There are no typed helpers or automatic subscription-state
tracking for these RFCs:

```go
op := `<establish-subscription xmlns="urn:ietf:params:xml:ns:yang:ietf-subscribed-notifications">
  <stream>NETCONF</stream>
</establish-subscription>`
var reply struct {
	netconf.RPCReply
	ID uint32 `xml:"urn:ietf:params:xml:ns:yang:ietf-subscribed-notifications id"`
}
if err := s.Call(ctx, op, &reply); err != nil {
	return err
}
log.Printf("subscription %d", reply.ID)
```

Use a separate session from the [RFC 5277](https://www.rfc-editor.org/rfc/rfc5277.html) examples. Register a handler before
calling, retain the returned ID, and decode subscription-state notifications
in your application. This example illustrates the generic RPC path; it does not
represent tested interoperability with these newer subscription RFCs.

## [RFC 8641](https://www.rfc-editor.org/rfc/rfc8641.html) — YANG Push

Use YANG Push to receive datastore values and changes, rather than an event
stream. [RFC 8641 — Subscription to YANG Notifications for Datastore Updates](https://www.rfc-editor.org/rfc/rfc8641.html)
extends the [RFC 8639](https://www.rfc-editor.org/rfc/rfc8639.html) subscription RPCs with datastore selection and update triggers:

- **Periodic:** receive selected data at a requested interval, such as interface counters every few seconds.
- **On-change:** receive changes when selected data changes, with optional dampening to combine rapid updates.

`push-update` carries a complete selected data snapshot. `push-change-update`
carries changes for an on-change subscription. `resync-subscription` requests a
fresh snapshot for an active on-change subscription.

The library has no typed YANG Push operations, update models, or local datastore
synchronization. On a supporting server, use custom RPCs through `Call` and decode
the payloads in your notification handler. Your application must handle snapshots,
patches, and resynchronization. This path has not been validated by the DUT suite.

## Session ownership

Keep subscription sessions dedicated so unrelated callers do not inherit active
subscriptions. The experimental pool does not restore subscriptions, replay
missed events, or manage notification consumers. Close the session when finished;
do not release a subscribed session back into the pool.
