package rpc

import (
	"context"
	"encoding/xml"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/carlmjohnson/be"
	"nemith.io/netconf"
	"nemith.io/netconf/testutil"
)

func mockSession(t *testing.T, rpcReplyInnerXML string) (*netconf.Session, *testutil.Transport) {
	t.Helper()
	tr := testutil.NewTransport(func(req string) []string {
		if strings.Contains(req, "<hello") {
			return []string{`<hello xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">
				<capabilities><capability>urn:ietf:params:netconf:base:1.0</capability></capabilities>
				<session-id>42</session-id></hello>`}
		}
		msgID := testutil.ExtractMessageID(req)
		if strings.Contains(req, "<close-session") {
			return []string{testutil.OKReply(msgID)}
		}
		return []string{testutil.Reply(msgID, rpcReplyInnerXML)}
	})
	s, err := netconf.NewSession(tr)
	be.NilErr(t, err)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		be.NilErr(t, s.Close(ctx))
	})
	return s, tr
}

func checkRequest(t *testing.T, tr *testutil.Transport, op any) {
	t.Helper()
	requests := tr.Outputs()
	be.Equal(t, 2, len(requests)) // hello and one RPC
	var req struct {
		XMLName   xml.Name `xml:"urn:ietf:params:xml:ns:netconf:base:1.0 rpc"`
		Operation string   `xml:",innerxml"`
	}
	be.NilErr(t, xml.Unmarshal([]byte(requests[1]), &req))
	want, err := xml.Marshal(op)
	be.NilErr(t, err)
	be.Equal(t, string(want), req.Operation)
}

const rpcErrorReply = `<rpc-error><error-type>application</error-type><error-tag>operation-failed</error-tag><error-severity>error</error-severity></rpc-error>`

func checkRPCError(t *testing.T, err error) {
	t.Helper()
	var rpcErrors netconf.RPCErrors
	if !errors.As(err, &rpcErrors) {
		t.Fatalf("expected NETCONF RPC error, got %v", err)
	}
}

func checkOKCall(t *testing.T, op interface {
	Call(context.Context, Caller) error
}) {
	t.Helper()
	t.Run("ok", func(t *testing.T) {
		s, tr := mockSession(t, "<ok/>")
		be.NilErr(t, op.Call(t.Context(), s))
		checkRequest(t, tr, op)
	})
	t.Run("missing ok", func(t *testing.T) {
		s, _ := mockSession(t, "<data/>")
		err := op.Call(t.Context(), s)
		be.Nonzero(t, err)
		be.In(t, "<ok> not received", err.Error())
	})
	t.Run("rpc error", func(t *testing.T) {
		s, _ := mockSession(t, rpcErrorReply)
		checkRPCError(t, op.Call(t.Context(), s))
	})
}

func TestExtantBool_MarshalXML(t *testing.T) {
	for _, tc := range []struct {
		name string
		ok   ExtantBool
		want string
	}{
		{"false", false, "<rpc-reply></rpc-reply>"},
		{"true", true, "<rpc-reply><ok></ok></rpc-reply>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reply := struct {
				XMLName xml.Name   `xml:"rpc-reply"`
				OK      ExtantBool `xml:"ok"`
			}{OK: tc.ok}
			got, err := xml.Marshal(reply)
			be.NilErr(t, err)
			be.Equal(t, tc.want, string(got))
		})
	}
}

func TestUnmarshalOk(t *testing.T) {
	tt := []struct {
		name  string
		input string
		want  bool
	}{
		{"selfclosing", "<foo><ok/></foo>", true},
		{"missing", "<foo></foo>", false},
		{"closetag", "<foo><ok></ok></foo>", true},
	}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			var v struct {
				XMLName xml.Name   `xml:"foo"`
				Ok      ExtantBool `xml:"ok"`
			}

			err := xml.Unmarshal([]byte(tc.input), &v)
			be.NilErr(t, err)
			be.Equal(t, tc.want, bool(v.Ok))
		})
	}
}

// A wrapped operation must keep its own XML name and namespace even when
// encoding/xml supplies the RPC field name "Operation" to MarshalXML.
func checkOperationXML[T any](t *testing.T, op T, want string) {
	t.Helper()
	wantRPC := `<rpc xmlns="urn:ietf:params:xml:ns:netconf:base:1.0" message-id="">` + want + `</rpc>`
	for _, tc := range []struct {
		name  string
		input any
		want  string
	}{
		{"value", op, want},
		{"pointer", &op, want},
		{"rpc value", netconf.NewRPC(op), wantRPC},
		{"rpc pointer", netconf.NewRPC(&op), wantRPC},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := xml.Marshal(tc.input)
			be.NilErr(t, err)
			be.Equal(t, tc.want, string(got))
		})
	}
}

func TestGet_MarshalXML(t *testing.T) {
	tests := []struct {
		name     string
		op       Get
		expected string
	}{
		{
			name:     "noFilter",
			op:       Get{},
			expected: `<get xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"></get>`,
		},
		{
			name: "withFilter",
			op: Get{
				Filter: SubtreeFilter(`<interfaces/>`),
			},
			expected: `<get xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><filter type="subtree"><interfaces/></filter></get>`,
		},
		{
			name: "report-all",
			op: Get{
				WithDefaults: DefaultsReportAll,
			},
			expected: `<get xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><with-defaults xmlns="urn:ietf:params:xml:ns:yang:ietf-netconf-with-defaults">report-all</with-defaults></get>`,
		},
		{
			name: "trim",
			op: Get{
				WithDefaults: DefaultsTrim,
			},
			expected: `<get xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><with-defaults xmlns="urn:ietf:params:xml:ns:yang:ietf-netconf-with-defaults">trim</with-defaults></get>`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkOperationXML(t, tt.op, tt.expected)
		})
	}
}

func TestGet_Call(t *testing.T) {
	const rpcReplyData = `<data><interfaces><interface><name>eth0</name></interface></interfaces></data>`

	sess, tr := mockSession(t, rpcReplyData)
	op := Get{}
	data, err := op.Call(t.Context(), sess)
	be.NilErr(t, err)
	checkRequest(t, tr, op)

	expectedData := `<interfaces><interface><name>eth0</name></interface></interfaces>`
	be.Equal(t, expectedData, string(data))

	sess, _ = mockSession(t, rpcErrorReply)
	_, err = op.Call(t.Context(), sess)
	checkRPCError(t, err)
}

func TestCall_Data(t *testing.T) {
	ops := map[string]interface {
		Call(context.Context, Caller) ([]byte, error)
	}{
		"get":        Get{},
		"get-config": GetConfig{Source: Running},
	}
	for name, op := range ops {
		for _, tc := range []struct {
			name, body, want string
			wantErr          bool
		}{
			{name: "data", body: "<data><a/></data>", want: "<a/>"},
			{name: "empty data", body: "<data/>"},
			{name: "no data", body: "", wantErr: true},
			{name: "ok", body: "<ok/>", wantErr: true},
		} {
			t.Run(name+"/"+tc.name, func(t *testing.T) {
				s, _ := mockSession(t, tc.body)
				got, err := op.Call(t.Context(), s)
				be.Equal(t, tc.wantErr, err != nil)
				be.Equal(t, tc.want, string(got))
			})
		}
	}
}
