package rpc

import (
	"encoding/xml"
	"errors"
	"testing"

	"github.com/carlmjohnson/be"
	"nemith.io/netconf"
)

func TestMarshalDatastore(t *testing.T) {
	tt := []struct {
		input     Datastore
		want      string
		shouldErr bool
	}{
		{Running, "<rpc><target><running/></target></rpc>", false},
		{Startup, "<rpc><target><startup/></target></rpc>", false},
		{Candidate, "<rpc><target><candidate/></target></rpc>", false},
		{Datastore("custom-store"), "<rpc><target><custom-store/></target></rpc>", false},
		{Datastore(""), "", true},
		{Datastore("<xml-elements>"), "", true},
	}

	for _, tc := range tt {
		t.Run(string(tc.input), func(t *testing.T) {
			v := struct {
				XMLName xml.Name  `xml:"rpc"`
				Target  Datastore `xml:"target"`
			}{Target: tc.input}

			got, err := xml.Marshal(&v)
			if !tc.shouldErr {
				be.NilErr(t, err)
			}
			be.Equal(t, tc.want, string(got))
		})
	}
}

func TestGetConfig_MarshalXML(t *testing.T) {
	tests := []struct {
		name     string
		op       GetConfig
		expected string
	}{
		{
			name: "basic",
			op: GetConfig{
				Source: Running,
			},
			expected: `<get-config xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><source><running/></source></get-config>`,
		},
		{
			name: "subtreeFilter",
			op: GetConfig{
				Source: Running,
				Filter: SubtreeFilter(netconf.RawXML(`<users/>`)),
			},
			expected: `<get-config xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><source><running/></source><filter type="subtree"><users/></filter></get-config>`,
		},
		{
			name: "xpathFilter",
			op: GetConfig{
				Source: Running,
				Filter: XPathFilter("/interfaces/interface/name", nil),
			},
			expected: `<get-config xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><source><running/></source><filter type="xpath" select="/interfaces/interface/name"></filter></get-config>`,
		},
		{
			name: "report-all",
			op: GetConfig{
				Source:       Running,
				WithDefaults: DefaultsReportAll,
			},
			expected: `<get-config xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><source><running/></source><with-defaults xmlns="urn:ietf:params:xml:ns:yang:ietf-netconf-with-defaults">report-all</with-defaults></get-config>`,
		},
		{
			name: "trim",
			op: GetConfig{
				Source:       Running,
				WithDefaults: DefaultsTrim,
			},
			expected: `<get-config xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><source><running/></source><with-defaults xmlns="urn:ietf:params:xml:ns:yang:ietf-netconf-with-defaults">trim</with-defaults></get-config>`,
		},
		{
			name: "explicit",
			op: GetConfig{
				Source:       Running,
				WithDefaults: DefaultsExplicit,
			},
			expected: `<get-config xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><source><running/></source><with-defaults xmlns="urn:ietf:params:xml:ns:yang:ietf-netconf-with-defaults">explicit</with-defaults></get-config>`,
		},
		{
			name: "report-all-tagged",
			op: GetConfig{
				Source:       Running,
				WithDefaults: DefaultsReportAllTagged,
			},
			expected: `<get-config xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><source><running/></source><with-defaults xmlns="urn:ietf:params:xml:ns:yang:ietf-netconf-with-defaults">report-all-tagged</with-defaults></get-config>`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkOperationXML(t, tt.op, tt.expected)
		})
	}
}

func TestGetConfig_Call(t *testing.T) {
	const data = `<top xmlns="http://example.com/schema/1.2/config"><users><user><name>root</name></user></users></top>`
	op := GetConfig{Source: Datastore("my-datastore")}
	s, tr := mockSession(t, "<data>"+data+"</data>")
	got, err := op.Call(t.Context(), s)
	be.NilErr(t, err)
	checkRequest(t, tr, op)
	be.Equal(t, data, string(got))

	s, _ = mockSession(t, rpcErrorReply)
	_, err = op.Call(t.Context(), s)
	checkRPCError(t, err)
}

func TestGetConfigReply_UnmarshalXMLMalformedReply(t *testing.T) {
	const malformed = `<rpc-reply><data><interfaces/></data></rpc>`
	var reply GetConfigReply
	err := xml.Unmarshal([]byte(malformed), &reply)
	var syntaxErr *xml.SyntaxError
	if !errors.As(err, &syntaxErr) {
		t.Fatalf("expected XML syntax error, got %v", err)
	}
	be.Equal(t, 0, len(reply.Config))
}

func TestEditConfig_MarshalXML(t *testing.T) {
	tests := []struct {
		name     string
		op       EditConfig
		expected string
	}{
		{
			name: "rawXML",
			op: EditConfig{
				Target: Running,
				Config: netconf.RawXML(`<interface><name>eth0</name></interface>`),
			},
			// Expect: <config>...content...</config>
			expected: `<edit-config xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><target><running/></target><config><interface><name>eth0</name></interface></config></edit-config>`,
		},
		{
			name: "structConfig",
			op: EditConfig{
				Target: Running,
				Config: struct {
					Name string `xml:"interface>name"`
				}{Name: "eth0"},
			},
			expected: `<edit-config xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><target><running/></target><config><interface><name>eth0</name></interface></config></edit-config>`,
		},
		{
			name: "urlConfig",
			op: EditConfig{
				Target: Candidate,
				Config: URL("https://example.com/config.xml"),
			},
			// Expect: <url>...</url> NOT wrapped in <config>
			expected: `<edit-config xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><target><candidate/></target><url>https://example.com/config.xml</url></edit-config>`,
		},
		{
			name: "optionsSet",
			op: EditConfig{
				Target:           Running,
				DefaultOperation: ReplaceConfig,
				TestOption:       TestThenSet,
				ErrorOption:      RollbackOnError,
				Config:           netconf.RawXML("foo"),
			},
			expected: `<edit-config xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><target><running/></target><default-operation>replace</default-operation><test-option>test-then-set</test-option><error-option>rollback-on-error</error-option><config>foo</config></edit-config>`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkOperationXML(t, tt.op, tt.expected)
		})
	}
}

func TestEditConfig_Call(t *testing.T) {
	checkOKCall(t, EditConfig{Target: Running, Config: netconf.RawXML(`<interface><name>eth0</name></interface>`)})
}

func TestCopyConfig_MarshalXML(t *testing.T) {
	tests := []struct {
		name     string
		op       CopyConfig
		expected string
	}{
		{
			name: "basic",
			op: CopyConfig{
				Source: URL("ftp://example.com/config.xml"),
				Target: Running,
			},
			expected: `<copy-config xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><source><url>ftp://example.com/config.xml</url></source><target><running/></target></copy-config>`,
		},
		{
			name: "startupToCandidate",
			op: CopyConfig{
				Source: Startup,
				Target: Candidate,
			},
			expected: `<copy-config xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><source><startup/></source><target><candidate/></target></copy-config>`,
		},
		{
			name: "runningToStartup",
			op: CopyConfig{
				Source: Running,
				Target: Startup,
			},
			expected: `<copy-config xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><source><running/></source><target><startup/></target></copy-config>`,
		},
		{
			name: "explicit",
			op: CopyConfig{
				Source:       Running,
				Target:       Startup,
				WithDefaults: DefaultsExplicit,
			},
			expected: `<copy-config xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><source><running/></source><target><startup/></target><with-defaults xmlns="urn:ietf:params:xml:ns:yang:ietf-netconf-with-defaults">explicit</with-defaults></copy-config>`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkOperationXML(t, tt.op, tt.expected)
		})
	}
}

func TestCopyConfig_Call(t *testing.T) {
	checkOKCall(t, CopyConfig{Source: URL("ftp://example.com/config.xml"), Target: Running})
}

func TestDeleteConfig_MarshalXML(t *testing.T) {
	tests := []struct {
		name     string
		op       DeleteConfig
		expected string
	}{
		{
			name: "basic",
			op: DeleteConfig{
				Target: Datastore("my-custom-datastore"),
			},
			expected: `<delete-config xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><target><my-custom-datastore/></target></delete-config>`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkOperationXML(t, tt.op, tt.expected)
		})
	}
}

func TestDeleteConfig_Call(t *testing.T) {
	checkOKCall(t, DeleteConfig{Target: Datastore("my-custom-datastore")})
}

func TestLock_MarshalXML(t *testing.T) {
	tests := []struct {
		name     string
		op       Lock
		expected string
	}{
		{
			name: "basic",
			op: Lock{
				Target: Running,
			},
			expected: `<lock xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><target><running/></target></lock>`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkOperationXML(t, tt.op, tt.expected)
		})
	}
}

func TestLock_Call(t *testing.T) {
	checkOKCall(t, Lock{Target: Running})
}

func TestUnlock_MarshalXML(t *testing.T) {
	tests := []struct {
		name     string
		op       Unlock
		expected string
	}{
		{
			name: "basic",
			op: Unlock{
				Target: Running,
			},
			expected: `<unlock xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><target><running/></target></unlock>`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkOperationXML(t, tt.op, tt.expected)
		})
	}
}

func TestUnlock_Call(t *testing.T) {
	checkOKCall(t, Unlock{Target: Running})
}

func TestPartialLock_MarshalXML(t *testing.T) {
	tests := []struct {
		name     string
		op       PartialLock
		expected string
	}{
		{
			name: "singleSelect",
			op: PartialLock{
				Select: []string{"/interfaces/interface[name='eth0']"},
			},
			expected: `<partial-lock xmlns="urn:ietf:params:xml:ns:netconf:partial-lock:1.0"><select>/interfaces/interface[name=&#39;eth0&#39;]</select></partial-lock>`,
		},
		{
			name: "multipleSelect",
			op: PartialLock{
				Select: []string{
					"/interfaces/interface[name='eth0']",
					"/interfaces/interface[name='eth1']",
				},
			},
			expected: `<partial-lock xmlns="urn:ietf:params:xml:ns:netconf:partial-lock:1.0"><select>/interfaces/interface[name=&#39;eth0&#39;]</select><select>/interfaces/interface[name=&#39;eth1&#39;]</select></partial-lock>`,
		},
		{
			name:     "comparison",
			op:       PartialLock{Select: []string{"/interfaces/interface[mtu < 1500]"}},
			expected: `<partial-lock xmlns="urn:ietf:params:xml:ns:netconf:partial-lock:1.0"><select>/interfaces/interface[mtu &lt; 1500]</select></partial-lock>`,
		},
		{
			name:     "markup",
			op:       PartialLock{Select: []string{"/a</select><select>/b"}},
			expected: `<partial-lock xmlns="urn:ietf:params:xml:ns:netconf:partial-lock:1.0"><select>/a&lt;/select&gt;&lt;select&gt;/b</select></partial-lock>`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkOperationXML(t, tt.op, tt.expected)
		})
	}
	t.Run("missing select", func(t *testing.T) {
		_, err := xml.Marshal(PartialLock{})
		be.Nonzero(t, err)
	})
}

func TestPartialLock_Call(t *testing.T) {
	const path = "/interfaces/interface[name='eth0']"
	op := PartialLock{Select: []string{path}}
	s, tr := mockSession(t, "<lock-id>1234</lock-id><locked-node>"+path+"</locked-node>")
	reply, err := op.Call(t.Context(), s)
	be.NilErr(t, err)
	checkRequest(t, tr, op)
	be.Equal(t, uint32(1234), reply.LockID)
	be.DeepEqual(t, []string{path}, reply.LockedNodes)

	for _, body := range []string{"", "<ok/>", "<lock-id>0</lock-id>"} {
		s, _ = mockSession(t, body)
		reply, err = op.Call(t.Context(), s)
		be.Nonzero(t, err)
		be.True(t, reply == nil)
	}

	s, _ = mockSession(t, rpcErrorReply)
	_, err = op.Call(t.Context(), s)
	checkRPCError(t, err)
}

func TestPartialUnlock_MarshalXML(t *testing.T) {
	tests := []struct {
		name     string
		op       PartialUnlock
		expected string
	}{
		{
			name: "basic",
			op: PartialUnlock{
				LockID: 1234,
			},
			expected: `<partial-unlock xmlns="urn:ietf:params:xml:ns:netconf:partial-lock:1.0"><lock-id>1234</lock-id></partial-unlock>`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkOperationXML(t, tt.op, tt.expected)
		})
	}
	t.Run("missing lock ID", func(t *testing.T) {
		_, err := xml.Marshal(PartialUnlock{})
		be.Nonzero(t, err)
	})
}

func TestPartialUnlock_Call(t *testing.T) {
	checkOKCall(t, PartialUnlock{LockID: 1234})
}

func TestValidate_MarshalXML(t *testing.T) {
	tests := []struct {
		name     string
		op       Validate
		expected string
	}{
		{
			name: "basic",
			op: Validate{
				Source: Running,
			},
			expected: `<validate xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><source><running/></source></validate>`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkOperationXML(t, tt.op, tt.expected)
		})
	}
}

func TestValidate_Call(t *testing.T) {
	checkOKCall(t, Validate{Source: Running})
}

func TestCommit_MarshalXML(t *testing.T) {
	tests := []struct {
		name     string
		op       Commit
		expected string
	}{
		{
			name:     "basic",
			op:       Commit{},
			expected: `<commit xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"></commit>`,
		},
		{
			name: "confirmed",
			op: Commit{
				Confirmed:      true,
				ConfirmTimeout: 300,
			},
			expected: `<commit xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><confirmed></confirmed><confirm-timeout>300</confirm-timeout></commit>`,
		},
		{
			name: "confirmedPersist",
			op: Commit{
				Confirmed: true,
				PersistID: "foobar",
			},
			expected: `<commit xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><confirmed></confirmed><persist>foobar</persist></commit>`,
		},
		{
			name: "confirmPersistID",
			op: Commit{
				PersistID: "foobar2",
			},
			expected: `<commit xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><persist-id>foobar2</persist-id></commit>`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkOperationXML(t, tt.op, tt.expected)
		})
	}
}

func TestCommit_Call(t *testing.T) {
	checkOKCall(t, Commit{Confirmed: true, ConfirmTimeout: 200})
}

func TestCancelCommit_MarshalXML(t *testing.T) {
	tests := []struct {
		name     string
		op       CancelCommit
		expected string
	}{
		{
			name:     "basic",
			op:       CancelCommit{},
			expected: `<cancel-commit xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"></cancel-commit>`,
		},
		{
			name: "persistID",
			op: CancelCommit{
				PersistID: "persist-123",
			},
			expected: `<cancel-commit xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><persist-id>persist-123</persist-id></cancel-commit>`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkOperationXML(t, tt.op, tt.expected)
		})
	}
}

func TestCancelCommit_Call(t *testing.T) {
	checkOKCall(t, CancelCommit{})
}

func TestDiscardChanges_MarshalXML(t *testing.T) {
	tests := []struct {
		name     string
		op       DiscardChanges
		expected string
	}{
		{
			name:     "basic",
			op:       DiscardChanges{},
			expected: `<discard-changes xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"></discard-changes>`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkOperationXML(t, tt.op, tt.expected)
		})
	}
}

func TestDiscardChanges_Call(t *testing.T) {
	checkOKCall(t, DiscardChanges{})
}

func TestInlineSource(t *testing.T) {
	checkOperationXML(t, Validate{Source: Config(netconf.RawXML("<item/>"))}, `<validate xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><source><config><item/></config></source></validate>`)
	checkOperationXML(t, CopyConfig{Source: Config(struct {
		Name string `xml:"name"`
	}{"a&b"}), Target: URL("file:///cfg")}, `<copy-config xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><source><config><name>a&amp;b</name></config></source><target><url>file:///cfg</url></target></copy-config>`)
	for _, op := range []any{Validate{}, Validate{Source: Config(nil)}, CopyConfig{Source: Running}, CopyConfig{Target: Candidate}, Validate{Source: (*URL)(nil)}, Validate{Source: URL("")}} {
		_, err := xml.Marshal(op)
		be.Nonzero(t, err)
	}
}

func TestRejectImplicitXML(t *testing.T) {
	for _, v := range []any{"<x/>", []byte("<x/>")} {
		for _, op := range []any{EditConfig{Target: Running, Config: v}, Get{Filter: SubtreeFilter(v)}, Validate{Source: Config(v)}} {
			_, err := xml.Marshal(op)
			be.Nonzero(t, err)
			be.In(t, "netconf.RawXML", err.Error())
		}
	}
}
