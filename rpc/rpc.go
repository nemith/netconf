package rpc

import (
	"context"
	"encoding/xml"

	"nemith.io/netconf"
)

// Deprecated: Use [netconf.Caller] instead.
//
//go:fix inline
type Caller = netconf.Caller

// Deprecated: Use [netconf.Empty] instead.
//
//go:fix inline
type ExtantBool = netconf.Empty

// Deprecated: Use [netconf.OKReply] instead.
//
//go:fix inline
type OkReply = netconf.OKReply

type Get struct {
	Filter       Filter
	WithDefaults WithDefaultsMode
}

func (rpc Get) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	req := struct {
		XMLName      xml.Name             `xml:"urn:ietf:params:xml:ns:netconf:base:1.0 get"`
		Filter       Filter               `xml:"filter,omitempty"`
		WithDefaults *withDefaultsElement `xml:",omitempty"`
	}{
		Filter: rpc.Filter,
	}

	if rpc.WithDefaults != "" {
		req.WithDefaults = &withDefaultsElement{Mode: rpc.WithDefaults}
	}

	return e.Encode(&req)
}

// Deprecated: Use [DataReply] with Data set to a *netconf.RawXML or a typed destination.
type GetReply struct {
	netconf.RPCReply
	Data struct {
		XML []byte `xml:",innerxml"`
	} `xml:"data"`
}

// Exec calls [Get.Call].
//
// Deprecated: Use [Get.Call] instead.
//
//go:fix inline
func (rpc Get) Exec(ctx context.Context, session *netconf.Session) ([]byte, error) {
	return rpc.Call(ctx, session)
}

// Call retrieves device configuration and state as XML.
func (op Get) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	var raw netconf.RawXML
	if err := op.Decode(ctx, caller, &raw); err != nil {
		return nil, err
	}
	return raw, nil
}

// Decode sends the RPC and decodes the <data> element into dst, a non-nil pointer.
// Its fields describe the children of <data>. Use *netconf.RawXML
// to capture the inner XML instead.
func (op Get) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, &DataReply{Data: dst})
}
