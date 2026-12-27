package netconf

import (
	"bytes"
	"encoding/xml"
	"errors"
	"slices"
	"testing"

	"github.com/carlmjohnson/be"
)

var rawXMLTests = []struct {
	name        string
	element     RawXML
	xml         []byte
	noUnmarshal bool
}{
	{
		name:    "empty",
		element: RawXML(""),
		xml:     []byte("<RawXML></RawXML>"),
	},
	{
		name:    "nil",
		element: nil,
		xml:     []byte("<RawXML></RawXML>"),
		// we will never unmarshal back into a nil (see "empty" testcase)
		noUnmarshal: true,
	},
	{
		name:    "textElement",
		element: RawXML("A man a plan a canal panama"),
		xml:     []byte("<RawXML>A man a plan a canal panama</RawXML>"),
	},
	{
		name:    "xml",
		element: RawXML("<foo><bar>hamburger</bar></foo>"),
		xml:     []byte("<RawXML><foo><bar>hamburger</bar></foo></RawXML>"),
	},
}

func TestRawXMLUnmarshal(t *testing.T) {
	for _, tc := range rawXMLTests {
		if tc.noUnmarshal {
			continue
		}

		t.Run(tc.name, func(t *testing.T) {
			var got RawXML
			err := xml.Unmarshal(tc.xml, &got)
			be.NilErr(t, err)
			be.Equal(t, string(tc.element), string(got))
		})
	}
}

func TestRawXMLMarshal(t *testing.T) {
	for _, tc := range rawXMLTests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := xml.Marshal(&tc.element)
			be.NilErr(t, err)
			be.Equal(t, string(tc.xml), string(got))
		})
	}
}

var helloMsgTestTable = []struct {
	name string
	raw  []byte
	msg  Hello
}{
	{
		name: "basic",
		raw:  []byte(`<hello xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><capabilities><capability>urn:ietf:params:netconf:base:1.0</capability><capability>urn:ietf:params:netconf:base:1.1</capability></capabilities></hello>`),
		msg: Hello{
			XMLName: xml.Name{
				Local: "hello",
				Space: "urn:ietf:params:xml:ns:netconf:base:1.0",
			},
			Capabilities: []string{
				"urn:ietf:params:netconf:base:1.0",
				"urn:ietf:params:netconf:base:1.1",
			},
		},
	},
	{
		name: "junos",
		raw: []byte(`<hello xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">
  <capabilities>
      <capability>urn:ietf:params:netconf:base:1.0</capability>
	  <capability>urn:ietf:params:netconf:capability:candidate:1.0</capability>
	  <capability>urn:ietf:params:netconf:capability:confirmed-commit:1.0</capability>
	  <capability>urn:ietf:params:netconf:capability:validate:1.0</capability>
	  <capability>urn:ietf:params:netconf:capability:url:1.0?scheme=http,ftp,file</capability>
	  <capability>urn:ietf:params:xml:ns:netconf:base:1.0</capability>
	  <capability>urn:ietf:params:xml:ns:netconf:capability:candidate:1.0</capability>
	  <capability>urn:ietf:params:xml:ns:netconf:capability:confirmed-commit:1.0</capability>
	  <capability>urn:ietf:params:xml:ns:netconf:capability:validate:1.0</capability>
	  <capability>urn:ietf:params:xml:ns:netconf:capability:url:1.0?scheme=http,ftp,file</capability>
	  <capability>urn:ietf:params:xml:ns:yang:ietf-netconf-monitoring</capability>
	  <capability>http://xml.juniper.net/netconf/jdm/1.0</capability>
  </capabilities>
  <session-id>410</session-id>
</hello>`),
		msg: Hello{
			XMLName: xml.Name{
				Local: "hello",
				Space: "urn:ietf:params:xml:ns:netconf:base:1.0",
			},
			Capabilities: []string{
				"urn:ietf:params:netconf:base:1.0",
				"urn:ietf:params:netconf:capability:candidate:1.0",
				"urn:ietf:params:netconf:capability:confirmed-commit:1.0",
				"urn:ietf:params:netconf:capability:validate:1.0",
				"urn:ietf:params:netconf:capability:url:1.0?scheme=http,ftp,file",
				"urn:ietf:params:xml:ns:netconf:base:1.0",
				"urn:ietf:params:xml:ns:netconf:capability:candidate:1.0",
				"urn:ietf:params:xml:ns:netconf:capability:confirmed-commit:1.0",
				"urn:ietf:params:xml:ns:netconf:capability:validate:1.0",
				"urn:ietf:params:xml:ns:netconf:capability:url:1.0?scheme=http,ftp,file",
				"urn:ietf:params:xml:ns:yang:ietf-netconf-monitoring",
				"http://xml.juniper.net/netconf/jdm/1.0",
			},
			SessionID: 410,
		},
	},
}

func TestUnmarshalHelloMsg(t *testing.T) {
	for _, tc := range helloMsgTestTable {
		t.Run(tc.name, func(t *testing.T) {
			var got Hello
			err := xml.Unmarshal(tc.raw, &got)
			be.NilErr(t, err)
			be.Equal(t, tc.msg.SessionID, got.SessionID)
			be.Equal(t, len(tc.msg.Capabilities), len(got.Capabilities))
		})
	}
}
func TestMarshalHelloMsg(t *testing.T) {
	for _, tc := range helloMsgTestTable {
		t.Run(tc.name, func(t *testing.T) {
			out, err := xml.Marshal(tc.msg)
			t.Logf("out: %s", out)
			be.NilErr(t, err)
		})
	}
}

func TestMarshalRPCMsg(t *testing.T) {
	tt := []struct {
		name      string
		operation any
		err       bool
		want      []byte
	}{
		{
			name:      "string",
			operation: "<foo><bar/></foo>",
			want:      []byte(`<rpc xmlns="urn:ietf:params:xml:ns:netconf:base:1.0" message-id="1"><foo><bar/></foo></rpc>`),
		},
		{
			name:      "byteslice",
			operation: []byte("<baz><qux/></baz>"),
			want:      []byte(`<rpc xmlns="urn:ietf:params:xml:ns:netconf:base:1.0" message-id="1"><baz><qux/></baz></rpc>`),
		},
		{
			name: "namedStruct",
			operation: struct {
				XMLName xml.Name `xml:"http://xml.juniper.net/junos/22.4R0/junos command"`
				Command string   `xml:",innerxml"`
			}{
				Command: "show bgp neighbors",
			},
			want: []byte(`<rpc xmlns="urn:ietf:params:xml:ns:netconf:base:1.0" message-id="1"><command xmlns="http://xml.juniper.net/junos/22.4R0/junos">show bgp neighbors</command></rpc>`),
		},
		/*
			{
				name: "unnamedStruct",
				operation: struct {
					Command string `xml:"command"`
				}{
					Command: "show version",
				},
			},*/
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			out, err := xml.Marshal(&RPC{
				MessageID: "1",
				Operation: tc.operation,
			})
			t.Logf("out: %s", out)

			if tc.err {
				be.Nonzero(t, err)
				return
			}

			be.NilErr(t, err)
			be.Equal(t, string(tc.want), string(out))
		})
	}
}

var replyJunosGetConfigError = []byte(`
<rpc-reply xmlns:junos="http://xml.juniper.net/junos/20.3R0/junos" xmlns="urn:ietf:params:xml:ns:netconf:base:1.0" message-id="1">
<rpc-error>
<error-type>protocol</error-type>
<error-tag>operation-failed</error-tag>
<error-severity>error</error-severity>
<error-message>syntax error, expecting &lt;candidate/&gt; or &lt;running/&gt;</error-message>
<error-info>
<bad-element>non-exist</bad-element>
</error-info>
</rpc-error>
</rpc-reply>
`)

func TestRPCReplyErr(t *testing.T) {
	warning := RPCError{Severity: SevWarning, Message: "warning"}
	first := RPCError{Severity: SevError, Tag: ErrOperationFailed, Message: "first"}
	second := RPCError{Severity: SevError, Tag: ErrInvalidValue, Message: "second"}
	missing := RPCError{Tag: ErrAccesDenied}
	unknown := RPCError{Severity: "fatal", Tag: ErrAccesDenied}
	padded := RPCError{Severity: "\nerror\n", Tag: ErrAccesDenied}
	for _, tc := range []struct {
		name string
		errs RPCErrors
		want RPCErrors
	}{
		{name: "zero value"},
		{name: "empty", errs: RPCErrors{}},
		{name: "warning", errs: RPCErrors{warning}},
		{name: "error", errs: RPCErrors{first}, want: RPCErrors{first}},
		{name: "mixed", errs: RPCErrors{warning, first, warning, second}, want: RPCErrors{first, second}},
		{name: "padded warning", errs: RPCErrors{{Severity: "\nwarning\n"}}},
		{name: "not a warning", errs: RPCErrors{missing, unknown, padded}, want: RPCErrors{missing, unknown, padded}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reply := RPCReply{RPCErrors: slices.Clone(tc.errs)}
			err := reply.Err()
			if len(tc.want) == 0 {
				be.NilErr(t, err)
			} else {
				var got RPCErrors
				be.True(t, errors.As(err, &got))
				be.DeepEqual(t, tc.want, got)
				var firstError RPCError
				be.True(t, errors.As(err, &firstError))
				be.DeepEqual(t, tc.want[0], firstError)
			}
			be.DeepEqual(t, tc.errs, reply.RPCErrors)
		})
	}
}

func TestRPCReplyAttributeRoundTrip(t *testing.T) {
	const input = `<rpc-reply xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"
		xmlns:x="urn:example" message-id="1" trace="abc" x:request-id="123"/>`
	var reply RPCReply
	be.NilErr(t, xml.Unmarshal([]byte(input), &reply))

	data, err := xml.Marshal(reply)
	be.NilErr(t, err)
	be.Equal(t, 1, bytes.Count(data, []byte(` xmlns="`)))

	var got RPCReply
	be.NilErr(t, xml.Unmarshal(data, &got))
	be.Equal(t, "1", got.MessageID)
	be.AllEqual(t, []xml.Attr{
		{Name: xml.Name{Local: "trace"}, Value: "abc"},
		{Name: xml.Name{Space: "urn:example", Local: "request-id"}, Value: "123"},
	}, got.Attributes)
}

func TestUnmarshalRPCReply(t *testing.T) {
	tt := []struct {
		name  string
		reply []byte
		want  any
	}{
		{
			name:  "error",
			reply: replyJunosGetConfigError,
			want: RPCReply{
				XMLName: xml.Name{
					Local: "rpc-reply",
					Space: "urn:ietf:params:xml:ns:netconf:base:1.0",
				},
				MessageID: "1",
				RPCErrors: []RPCError{
					{
						Type:     ErrTypeProtocol,
						Tag:      ErrOperationFailed,
						Severity: SevError,
						Message:  "syntax error, expecting <candidate/> or <running/>",
						Info:     []byte("\n<bad-element>non-exist</bad-element>\n"),
					},
				},
			},
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			var got RPCReply
			err := xml.Unmarshal(tc.reply, &got)
			be.NilErr(t, err)
			want := tc.want.(RPCReply)
			be.Equal(t, want.MessageID, got.MessageID)
			be.Equal(t, len(want.RPCErrors), len(got.RPCErrors))
		})
	}

}
