---
title: NMDA datastores
description: Read applied configuration and operational state, inspect origins, and stage edits with NETCONF in Go.
---

Use `nemith.io/netconf/rpc/nmda` to ask a device which configuration it
intends to apply and which values it actually uses. The package implements
`<get-data>` and `<edit-data>` from [RFC 8526](https://www.rfc-editor.org/rfc/rfc8526.html).
Check the device's YANG library for `ietf-netconf-nmda` and its enabled
features. A server can implement the module without listing it separately
in `<hello>`.

## Choose a datastore

| Datastore | What a read returns |
| --- | --- |
| `nmda.Running` | Current configuration before device transformations |
| `nmda.Intended` | Configuration the device tries to apply after expanding templates and removing inactive entries |
| `nmda.Operational` | Applied configuration and runtime state |
| `nmda.Candidate` | Staged configuration awaiting commit |
| `nmda.Startup` | Configuration used at boot |

For a drift check, request the same subtree from `Intended` and
`Operational` with `ConfigFilter: new(true)`. Compare the values by model path
and list key. XML prefixes and element ordering can vary between replies.
See [RFC 8342](https://www.rfc-editor.org/rfc/rfc8342.html) for datastore semantics.

## Read applied interface configuration

The examples assume a context `ctx` and an open session `s`. Import
`nemith.io/netconf/rpc/nmda` for the operations and `nemith.io/netconf/rpc`
for shared options.

```go
op := nmda.GetData{
	Datastore: nmda.Operational,
	Filter: rpc.SubtreeFilter(
		netconf.RawXML(`<interfaces xmlns="urn:ietf:params:xml:ns:yang:ietf-interfaces"/>`),
	),
	ConfigFilter: new(true),
	WithOrigin:   true,
}
data, err := op.Call(ctx, s)
if err != nil {
	return err
}
fmt.Printf("%s\n", data)
```

Omit `ConfigFilter` to include configuration and state. Use `new(false)`
to select state only. `MaxDepth: 1` returns the selected nodes without
children. The default depth is unbounded.

`WithOrigin` requests annotations that tell you where a configuration value
came from. It requires the optional `origin` feature. To select values by
origin, set `OriginFilter` or `NegatedOriginFilter`. These options apply to
the operational datastore. For example, exclude default values and select
a single interface by XPath on servers that support XPath.

```go
op.Filter = rpc.XPathFilter(
	`/if:interfaces/if:interface[if:name="eth0"]`,
	map[string]string{"if": "urn:ietf:params:xml:ns:yang:ietf-interfaces"},
)
op.NegatedOriginFilter = []nmda.Origin{nmda.OriginDefault}
data, err = op.Call(ctx, s)
if err != nil {
	return err
}
```

`GetData.Call` returns the XML inside `<data>`, which can contain multiple
top-level elements. An empty `<data/>` means the query matched nothing.
Namespace bindings declared on `<rpc-reply>` or `<data>` are outside that
fragment. To resolve inherited prefixes, decode the full envelope using
[Session.Call or Session.Do](rpcs.md).

Use `WithDefaults` with a supported `rpc.WithDefaultsMode`. For operational
reads, check for both `:with-defaults` and `:with-operational-defaults`.

## Stage a candidate edit

Use a single session for the entire transaction. With a [pool](pool.md),
acquire a session first. The following edit assumes you already hold the
candidate lock and the device supports the IETF system model.

```go
edit := nmda.EditData{
	Datastore:        nmda.Candidate,
	DefaultOperation: rpc.MergeConfig,
	Config: netconf.RawXML(`<system xmlns="urn:ietf:params:xml:ns:yang:ietf-system"><hostname>edge-01</hostname></system>`),
}
if err := edit.Call(ctx, s); err != nil {
	return err
}
```

A successful call confirms that the server accepted the edit. Review the
candidate with `nmda.GetData`, then use `rpc.Commit` or `rpc.DiscardChanges`
on the same session before releasing the lock. `Intended` and `Operational`
are read-only. Other write targets depend on the server.

`Config` accepts trusted `netconf.RawXML`, a struct whose fields
describe the children of `<config>`, or an `rpc.URL` on servers with URL
support. Use struct fields for values that need XML escaping.

## Try it on a test device

The [integration suite](development.md) exercises operational reads and
candidate edits on Netopeer2 2.8.21 over both NETCONF 1.0 and 1.1. The edit
test reads the staged value back with XPath, checks that running stayed
unchanged, and discards the edit.

```sh
bash inttest/run.sh netopeer2 -run '^Test(ROGetData|RWEditData)$'
```
