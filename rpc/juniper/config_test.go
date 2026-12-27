package juniper

import (
	"context"
	"encoding/xml"
	"errors"
	"testing"

	"github.com/carlmjohnson/be"
	"nemith.io/netconf"
)

func TestConfigurationXML(t *testing.T) {
	checkXML(t, GetConfiguration{Database: "committed", Format: FormatSet, Filter: netconf.RawXML("<system/>")},
		`<get-configuration database="committed" format="set"><configuration><system/></configuration></get-configuration>`)
	checkXML(t, GetConfiguration{Compare: "rollback", Rollback: new(uint(0))},
		`<get-configuration compare="rollback" rollback="0"></get-configuration>`)
	checkXML(t, OpenConfiguration{Private: true}, `<open-configuration><private></private></open-configuration>`)
	checkXML(t, OpenConfiguration{Ephemeral: true}, `<open-configuration><ephemeral></ephemeral></open-configuration>`)
	checkXML(t, OpenConfiguration{EphemeralInstance: "one&two"},
		`<open-configuration><ephemeral-instance>one&amp;two</ephemeral-instance></open-configuration>`)
	checkXML(t, CloseConfiguration{}, `<close-configuration></close-configuration>`)
	checkXML(t, LoadConfiguration{Rollback: new(uint(0))}, `<load-configuration rollback="0"></load-configuration>`)
	checkXML(t, LoadConfiguration{Action: "merge", Format: FormatXML, Config: "<system/>"},
		`<load-configuration action="merge" format="xml"><configuration><system/></configuration></load-configuration>`)
	checkXML(t, LoadConfiguration{Action: "set", Config: "set interfaces ae0 description a&b"},
		`<load-configuration action="set" format="text"><configuration-set>set interfaces ae0 description a&amp;b</configuration-set></load-configuration>`)
	checkXML(t, LoadConfiguration{Format: FormatText, Config: "system { host-name edge; }"},
		`<load-configuration format="text"><configuration-text>system { host-name edge; }</configuration-text></load-configuration>`)
	checkXML(t, LoadConfiguration{Format: FormatJSON, Config: `{"system":{}}`},
		`<load-configuration format="json"><configuration-json>{&#34;system&#34;:{}}</configuration-json></load-configuration>`)
	checkXML(t, LoadConfiguration{Format: FormatText, URL: "/var/tmp/config.txt"},
		`<load-configuration format="text" url="/var/tmp/config.txt"></load-configuration>`)
	checkXML(t, CommitConfiguration{Check: true}, `<commit-configuration><check></check></commit-configuration>`)
	checkXML(t, CommitConfiguration{Confirmed: true, ConfirmTimeout: 5, Log: "a & b"},
		`<commit-configuration><confirmed></confirmed><confirm-timeout>5</confirm-timeout><log>a &amp; b</log></commit-configuration>`)
}

func TestInvalidConfiguration(t *testing.T) {
	for _, op := range []any{
		OpenConfiguration{},
		OpenConfiguration{Private: true, Ephemeral: true},
		OpenConfiguration{Ephemeral: true, EphemeralInstance: "bad"},
		LoadConfiguration{},
		LoadConfiguration{URL: "config", Config: "<system/>"},
		LoadConfiguration{Rollback: new(uint(50))},
		LoadConfiguration{Rollback: new(uint(0)), Config: "<system/>"},
		LoadConfiguration{Action: "set", Format: FormatXML, Config: "<system/>"},
		LoadConfiguration{Format: "unknown", Config: "config"},
		LoadConfiguration{Action: "unknown", Config: "config"},
		CommitConfiguration{Confirmed: true, Check: true},
		CommitConfiguration{ConfirmTimeout: 1},
	} {
		if b, err := xml.Marshal(netconf.NewRPC(op)); err == nil {
			t.Errorf("unexpectedly encoded %#v as %s", op, b)
		}
	}
}

func TestConfigurationCalls(t *testing.T) {
	ok, _ := session(t, "<ok/>")
	failed, _ := session(t, rpcErr)
	missing, _ := session(t, "<data/>")
	load := LoadConfiguration{Action: "set", Config: "set system host-name edge"}
	for _, op := range []interface {
		Call(context.Context, netconf.Caller) error
	}{
		OpenConfiguration{Private: true}, load, CommitConfiguration{Check: true}, CloseConfiguration{},
	} {
		be.NilErr(t, op.Call(t.Context(), ok))
		var errs netconf.RPCErrors
		be.True(t, errors.As(op.Call(t.Context(), failed), &errs))
		err := op.Call(t.Context(), missing)
		be.Nonzero(t, err)
		be.In(t, "<ok> not received", err.Error())
	}
	for _, tc := range []struct {
		body    string
		wantErr string
	}{
		{"<ok/>", ""},
		{"<load-error-count>2</load-error-count>", "2 load errors"},
		{rpcErr, "operation failed"},
	} {
		s, _ := session(t, "<load-configuration-results>"+tc.body+"</load-configuration-results>")
		err := load.Call(t.Context(), s)
		if tc.wantErr == "" {
			be.NilErr(t, err)
		} else {
			be.Nonzero(t, err)
			be.In(t, tc.wantErr, err.Error())
		}
	}
}
