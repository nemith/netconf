package rpc

import (
	"encoding/xml"
	"testing"

	"github.com/carlmjohnson/be"
)

func TestGetSchema(t *testing.T) {
	const ns = "urn:ietf:params:xml:ns:yang:ietf-netconf-monitoring"
	const start = `<get-schema xmlns="` + ns + `"><identifier>example</identifier>`
	op := GetSchema{Identifier: "example"}
	checkOperationXML(t, op, start+"</get-schema>")
	_, err := xml.Marshal(GetSchema{})
	be.Nonzero(t, err)
	yin := GetSchema{Identifier: "example", Version: "2026-01-01", Format: "yin"}
	checkOperationXML(t, yin, start+"<version>2026-01-01</version><format>yin</format></get-schema>")
	const module = `<module xmlns="urn:ietf:params:xml:ns:yang:yin:1" name="example"/>`
	for _, tc := range []struct {
		op         GetSchema
		body, want string
	}{
		{op, "x &lt; y &amp; z", "x < y & z"},
		{op, "<![CDATA[x < y]]>", "x < y"},
		{yin, module, module},
	} {
		s, tr := mockSession(t, `<data xmlns="`+ns+`">`+tc.body+"</data>")
		got, err := tc.op.Call(t.Context(), s)
		be.NilErr(t, err)
		be.Equal(t, tc.want, string(got))
		checkRequest(t, tr, tc.op)
	}
	s, _ := mockSession(t, "<data/>")
	_, err = op.Call(t.Context(), s)
	be.Nonzero(t, err)
	s, _ = mockSession(t, rpcErrorReply)
	_, err = op.Call(t.Context(), s)
	checkRPCError(t, err)
}
