package rpc

import (
	"encoding/xml"
	"testing"

	"github.com/carlmjohnson/be"
	"nemith.io/netconf"
)

func TestKillSession_MarshalXML(t *testing.T) {
	op := KillSession{SessionID: 42}
	const want = `<kill-session xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><session-id>42</session-id></kill-session>`
	const wantRPC = `<rpc xmlns="urn:ietf:params:xml:ns:netconf:base:1.0" message-id="">` + want + `</rpc>`

	for _, tc := range []struct {
		name  string
		input any
		want  string
	}{
		{"standalone", &op, want},
		{"rpc pointer", netconf.NewRPC(&op), wantRPC},
		{"rpc value", netconf.NewRPC(op), wantRPC},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := xml.Marshal(tc.input)
			be.NilErr(t, err)
			be.Equal(t, tc.want, string(got))
		})
	}
}
