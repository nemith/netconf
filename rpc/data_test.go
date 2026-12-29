package rpc

import (
	"context"
	"encoding/xml"
	"testing"

	"github.com/carlmjohnson/be"
	"nemith.io/netconf"
)

func TestDataReply(t *testing.T) {
	const open = `<rpc-reply xmlns="urn:ietf:params:xml:ns:netconf:base:1.0" xmlns:x="urn:example" message-id="42" x:trace="a">`
	var dst struct {
		Names []string `xml:"urn:example name"`
	}
	r := DataReply{Data: &dst}
	body := `<x:data/><data><x:name>A</x:name><x:name>B</x:name></data><rpc-error><error-severity>warning</error-severity></rpc-error>`
	be.NilErr(t, xml.Unmarshal([]byte(open+body+"</rpc-reply>"), &r))
	be.Equal(t, "42", r.MessageID)
	be.Equal(t, "a", r.Attributes[0].Value)
	be.Equal(t, 1, len(r.RPCErrors))
	be.Equal(t, 2, len(dst.Names))
	be.Equal(t, "B", dst.Names[1])
	for _, invalid := range []string{"<x:data/>", "<ok/>", "<data/><data/>"} {
		be.Nonzero(t, xml.Unmarshal([]byte(open+invalid+"</rpc-reply>"), &r))
	}
	var raw netconf.RawXML
	r.Data = &raw
	be.NilErr(t, xml.Unmarshal([]byte(open+"<data/></rpc-reply>"), &r))
	be.Equal(t, 0, len(raw))
}

func TestDecodeData(t *testing.T) {
	for _, op := range []interface {
		Decode(context.Context, netconf.Caller, any) error
	}{Get{}, GetConfig{Source: Running}} {
		s, _ := mockSession(t, `<data xmlns:x="urn:example"><x:name>A</x:name></data>`)
		var dst struct {
			Name string `xml:"urn:example name"`
		}
		be.NilErr(t, op.Decode(t.Context(), s, &dst))
		be.Equal(t, "A", dst.Name)
		be.Nonzero(t, op.Decode(t.Context(), s, nil))
		s, _ = mockSession(t, rpcErrorReply)
		checkRPCError(t, op.Decode(t.Context(), s, &dst))
	}
}
