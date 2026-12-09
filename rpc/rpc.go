package rpc

import (
	"context"
	"encoding/xml"

	"nemith.io/netconf"
)

// Caller sends an operation, checks the reply for NETCONF errors, and decodes
// the response. It is implemented by netconf.Session and pool sessions.
type Caller interface {
	Call(context.Context, any, any) error
}

type ExtantBool bool

func (b ExtantBool) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	if !b {
		return nil
	}
	// This produces a empty start/end tag (i.e <tag></tag>) vs a self-closing
	// tag (<tag/>) which should be the same in XML, however I know certain
	// vendors may have issues with this format. We may have to process this
	// after xml encoding.
	//
	// See https://github.com/golang/go/issues/21399
	// or https://github.com/golang/go/issues/26756 for a different hack.
	return e.EncodeElement(struct{}{}, start)
}

func (b *ExtantBool) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	*b = true
	return d.Skip()
}

type OkReply struct {
	netconf.RPCReply
	OK ExtantBool `xml:"ok"`
}

type Get struct {
	Filter       Filter
	WithDefaults WithDefaultsMode
}

func (rpc *Get) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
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
func (rpc *Get) Exec(ctx context.Context, session *netconf.Session) ([]byte, error) {
	return rpc.Call(ctx, session)
}

// Call retrieves device configuration and state as XML.
func (rpc *Get) Call(ctx context.Context, session Caller) ([]byte, error) {
	var resp GetReply
	if err := session.Call(ctx, rpc, &resp); err != nil {
		return nil, err
	}

	return resp.Data.XML, nil
}
