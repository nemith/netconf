---
title: RPCs and XML
description: Choose typed operations, custom XML types, or streaming reply parsing.
---

## Typed operations

Use the `rpc` package to call standard NETCONF RPCs without writing request or
reply XML. It provides operations defined by:

- [RFC 6241 — Network Configuration Protocol (NETCONF)](https://www.rfc-editor.org/rfc/rfc6241.html):
  configuration retrieval and editing, locking, commits, validation, and session control.
- [RFC 5277 — NETCONF Event Notifications](https://www.rfc-editor.org/rfc/rfc5277.html):
  notification subscriptions.
- [RFC 5717 — Partial Lock Remote Procedure Call (RPC) for NETCONF](https://www.rfc-editor.org/rfc/rfc5717.html):
  partial locking and unlocking.

Retrieval operations also support
[RFC 6243 — With-defaults Capability for NETCONF](https://www.rfc-editor.org/rfc/rfc6243.html).
Their `Call` methods encode the request, check NETCONF errors, and return typed
results.

```go
data, err := (rpc.GetConfig{Source: rpc.Running}).Call(ctx, s)
if err != nil {
	return err
}
fmt.Printf("%s\n", data)
```

For [NMDA datastores](nmda.md), use `rpc/nmda`. Its `GetData` and `EditData`
operations have their own datastore type. They share `rpc.Filter`,
`rpc.WithDefaultsMode`, and `rpc.DefaultOperation` with the base operations.

Typed operations accept `netconf.Caller`, implemented by `*netconf.Session`,
`*pool.Session`, and `*pool.Pool`. Use an acquired session for operations that
depend on session state, such as a lock followed by an edit and unlock.

## Decode data into a Go value

Use `Decode` with `rpc.Get`, `rpc.GetConfig`, or `nmda.GetData` to decode
the children of `<data>` with the original namespace context. The destination
can also implement `xml.Unmarshaler`.

```go
var config struct {
    Hostname string `xml:"urn:example:system hostname"`
}
op := rpc.GetConfig{Source: rpc.Running}
if err := op.Decode(ctx, s, &config); err != nil {
    return err
}
```

For raw inner XML, use `op.Call(ctx, s)`. To inspect envelope attributes and
warnings, create `reply := rpc.DataReply{Data: &config}` and pass `&reply`
to `s.Call(ctx, op, &reply)`. Use `nmda.DataReply` for `get-data`.

## Discover YANG modules

Check for `:yang-library:1.1` first. Set `Legacy` for devices that advertise
only `:yang-library:1.0`. The library exposes implemented modules separately
from imports. Each datastore references a schema and each schema lists the
module sets it uses. Legacy devices return one unnamed set.

```go
_, modern := s.ServerCapabilities().Lookup(":yang-library:1.1")
lib, err := (rpc.GetYANGLibrary{Legacy: !modern}).Call(ctx, s)
if err != nil {
    return err
}
for _, set := range lib.ModuleSets {
    for _, m := range set.Modules {
        fmt.Println(m.Name, m.Revision, m.Features)
    }
}
```

## Retrieve a schema

Use [RFC 6022](https://www.rfc-editor.org/rfc/rfc6022.html#section-3.1)
`get-schema` for modules that advertise a `NETCONF` location under
`/netconf-state/schemas`. Set `Version` to disambiguate revisions. The
default format is YANG. Use `Format: "yin"` for YIN XML.

```go
schema, err := (rpc.GetSchema{Identifier: "ietf-interfaces"}).Call(ctx, s)
if err != nil {
    return err
}
fmt.Printf("%s\n", schema)
```

## Capability parameters

Use `s.ServerCapabilities().Has(uri)` for an exact match. For a capability with
parameters, pass the base URI to `Lookup`. A leading `:` expands to the
standard NETCONF capability prefix.

```go
if params, ok := s.ServerCapabilities().Lookup(":with-defaults:1.0"); ok {
    fmt.Println(params.Get("basic-mode"))
}
```

## Custom operations with Call

Use `Session.Call` for vendor-specific RPCs or your own request and reply types
while keeping automatic NETCONF error checking.

`Session.Call(ctx, op, reply)` encodes an operation, checks the response for
NETCONF errors other than warnings, and decodes the complete `<rpc-reply>` into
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

`Call` accepts replies up to 128 MiB by default. A larger reply fails with
`netconf.ErrMessageTooLarge` and closes the session. Change the limit with
`netconf.WithMaxReplySize` when you create the session. Decoding can use several
times the size of the reply in memory.

## Streaming replies with Do

Use `Do` to process a reply as a stream or bring your own XML parser.

`Do` returns a `*netconf.Message`, which implements `io.ReadCloser`. It gives you
the full reply envelope and lets you use `encoding/xml` or another parser.
Close every message so the session can process subsequent messages.

**Keep the context active until you read the reply to EOF or close the message.**
If you cancel it or the deadline expires before then, the client closes the
entire NETCONF session. Other RPCs on that session can fail too. If a helper
returns a message for its caller to read, let the caller manage the context.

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
`Err()` returns every entry that isn't a warning, including those with a missing
or unknown severity. Warnings remain available in `RPCReply.RPCErrors`.

`Do` and `Message.Decode` do not limit the size of a reply. If you don't trust
the server, use `io.LimitReader` and give the context a deadline. To give up on a
reply early, cancel the context before calling `Close`, which otherwise reads the
rest of the reply.

## Inspecting errors

Inspect errors to distinguish device-reported failures from connection,
deadline, or XML decoding failures.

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

## Configuration sources and targets

Use a datastore or `rpc.URL` for the target of `rpc.CopyConfig`. For the
source of `rpc.CopyConfig` or `rpc.Validate`, use a datastore, a URL, or
wrap the children of an inline configuration with `rpc.Config`.

```go
src := rpc.Config(netconf.RawXML(`<system xmlns="urn:example"/>`))
err := (rpc.Validate{Source: src}).Call(ctx, s)
```

When migrating a custom source, remove any existing `<source>` and
`<config>` wrappers before passing the content to `rpc.Config`.

### Migrating raw XML inputs

For `rpc.EditConfig`, `nmda.EditData`, `rpc.Config` and `rpc.SubtreeFilter`,
wrap trusted XML strings or byte slices in `netconf.RawXML`. Bare strings
and byte slices now return an encoding error. Use a struct for values
that need XML escaping.

```go
filter := rpc.SubtreeFilter(netconf.RawXML(`<system xmlns="urn:example"/>`))
edit := rpc.EditConfig{Target: rpc.Candidate, Config: netconf.RawXML(payload)}
```
