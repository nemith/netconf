package rpc

import (
	"context"
	"encoding/xml"

	"nemith.io/netconf"
)

// Caller is an alias for [netconf.Caller].
type Caller = netconf.Caller

// ExtantBool is an alias for [netconf.ExtantBool].
type ExtantBool = netconf.ExtantBool

// OkReply is an alias for [netconf.OkReply].
type OkReply = netconf.OkReply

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
func (rpc Get) Call(ctx context.Context, session Caller) ([]byte, error) {
	var resp GetReply
	if err := session.Call(ctx, rpc, &resp); err != nil {
		return nil, err
	}

	return resp.Data.XML, nil
}
