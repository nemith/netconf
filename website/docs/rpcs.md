---
title: RPCs and XML
description: Choose typed operations, custom XML types, or streaming reply parsing.
---

## Typed operations

The `rpc` package supplies operations such as `Get`, `GetConfig`, `EditConfig`,
`Lock`, `Unlock`, and `CreateSubscription`. Their `Call` methods construct the
operation, check NETCONF errors, and return operation-specific results.

```go
data, err := (rpc.GetConfig{Source: rpc.Running}).Call(ctx, s)
if err != nil {
	return err
}
fmt.Printf("%s\n", data)
```

Typed operations accept `rpc.Caller`, implemented by `*netconf.Session`,
`*pool.Session`, and `*pool.Pool`. Use an acquired session for operations that
depend on session state, such as a lock followed by an edit and unlock.

## Custom operations with Call

`Session.Call(ctx, op, reply)` encodes an operation, checks the response for
severity-error NETCONF errors, and decodes the complete `<rpc-reply>` into
`reply`. Pass a pointer to your reply type, or `nil` to check errors without
decoding a result.

```go
op := struct {
	XMLName xml.Name `xml:"urn:ietf:params:xml:ns:netconf:base:1.0 get"`
}{}
var reply struct {
	netconf.RPCReply
	Data struct {
		XML []byte `xml:",innerxml"`
	} `xml:"data"`
}
if err := s.Call(ctx, &op, &reply); err != nil {
	return err
}
fmt.Printf("%s\n", reply.Data.XML)
```

Use XML tags or implement `xml.Marshaler` for your operation. You can also pass
raw operation XML as a string, such as `"<get/>"`. `Call` consumes and closes the
response before returning.

## Streaming replies with Do

`Do` returns a `*netconf.Message`, which implements `io.ReadCloser`. It gives you
the full reply envelope and lets you use `encoding/xml` or another parser.
Close every message so the session can process subsequent messages.

```go
msg, err := s.Do(ctx, netconf.NewRPC("<get/>"))
if err != nil {
	return err
}
defer msg.Close()

var reply struct {
	netconf.RPCReply
	Data netconf.RawXML `xml:"data"`
}
if err := xml.NewDecoder(msg).Decode(&reply); err != nil {
	return err
}
if err := msg.Close(); err != nil {
	return err
}
if err := reply.Err(); err != nil {
	return err
}
```

`Message.Decode(&reply)` is a convenience alternative that decodes with
`encoding/xml` and closes the message, including on decoding failure.

**Neither `Do` nor `Message.Decode` checks NETCONF RPC errors.** Call
`RPCReply.Err()` after decoding, or inspect the error elements in your own parser.
`Err()` returns only severity-error entries; warnings remain available in
`RPCReply.RPCErrors`.

## Inspecting errors

`Call` can return transport errors, context errors, XML errors, or NETCONF
`RPCErrors`. Use `errors.As` to inspect a server error:

```go
var rpcErr netconf.RPCError
if errors.As(err, &rpcErr) {
	log.Printf("NETCONF %s: %s", rpcErr.Tag, rpcErr.Message)
}
```

A failed or canceled RPC does not prove the device did not execute it. Decide
whether retrying is appropriate for the operation and its server-side state.

## Migrating from Exec

`Exec` is deprecated in favor of `Call`. The deprecated wrappers carry
`//go:fix inline` annotations for migration with a Go toolchain supporting them:

```sh
go fix ./...
```

The rename preserves the distinction between high-level `Call` error checking
and low-level `Do` reply handling.
