package junos

import (
	"context"
	"encoding/xml"
	"errors"
	"strings"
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
	checkXML(t, LoadConfiguration{Action: "merge", Format: FormatXML, XML: netconf.RawXML("<system/>")},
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
		LoadConfiguration{URL: "config", XML: netconf.RawXML("<system/>")},
		LoadConfiguration{Rollback: new(uint(50))},
		LoadConfiguration{Rollback: new(uint(0)), XML: netconf.RawXML("<system/>")},
		LoadConfiguration{Action: "set", Format: FormatXML, XML: netconf.RawXML("<system/>")},
		LoadConfiguration{Config: "<system/>"},
		LoadConfiguration{XML: netconf.RawXML("<system/>"), Format: FormatText},
		LoadConfiguration{XML: netconf.RawXML("<system/>"), Config: "text"},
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

func TestEmptyConfigurationReply(t *testing.T) {
	s, _ := session(t, "\n")
	be.NilErr(t, OpenConfiguration{Private: true}.Call(t.Context(), s))
	be.NilErr(t, CloseConfiguration{}.Call(t.Context(), s))
	be.Nonzero(t, LoadConfiguration{Rollback: new(uint(0))}.Call(t.Context(), s))
	be.Nonzero(t, CommitConfiguration{Check: true}.Call(t.Context(), s))
}

func TestConfigurationCalls(t *testing.T) {
	ok, _ := session(t, "<ok/>")
	failed, _ := session(t, rpcErr)
	missing, _ := session(t, "<data/>")
	load := LoadConfiguration{Action: "set", Config: "set system host-name edge"}
	for _, op := range []interface {
		Call(context.Context, netconf.Caller) error
	}{
		OpenConfiguration{Private: true}, load, CloseConfiguration{},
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

func TestCommitConfigurationReplies(t *testing.T) {
	const (
		check0    = "<routing-engine><name>re0</name><commit-check-success/></routing-engine>"
		check1    = "<routing-engine><name>re1</name><commit-check-success/></routing-engine>"
		commit0   = "<routing-engine><name>re0</name><commit-success/></routing-engine>"
		commit1   = "<routing-engine><name>re1</name><commit-success/></routing-engine>"
		nativeErr = `<xnm:error xmlns:xnm="http://xml.juniper.net/xnm/1.1/xnm"><message>invalid configuration</message></xnm:error>`
	)
	results := func(body string) string {
		return `<commit-results xmlns="http://xml.juniper.net/junos/24.4R2/junos">` + body + "</commit-results>"
	}
	engine := func(name, body string) string {
		return "<routing-engine><name>" + name + "</name>" + body + "</routing-engine>"
	}
	warning := strings.Replace(rpcErr, ">error<", ">warning<", 1)
	check := CommitConfiguration{Check: true}
	commit := CommitConfiguration{}
	sync := CommitConfiguration{Synchronize: true}
	for _, tc := range []struct {
		name    string
		op      CommitConfiguration
		body    string
		wantErr string
	}{
		{"flattened commit", commit, "<ok/>", ""},
		{"flattened check", check, "<ok/>", ""},
		{"commit", commit, results(commit0), ""},
		{"check", check, results(check0), ""},
		{"synchronized", sync, results(check0 + check1 + commit1 + commit0), ""},
		{"synchronized with ok", sync, results(check0+check1+commit1+commit0) + "<ok/>", ""},
		{"incomplete synchronization with ok", sync, results(check0+check1+commit0) + "<ok/>", "re1"},
		{"check alone cannot confirm commit", commit, results(check0), "commit-success"},
		{"commit cannot confirm check", check, results(commit0), "commit-check-success"},
		{"incomplete synchronization", sync, results(check0 + check1 + commit0), "re1"},
		{"missing result", commit, "<data/>", "commit-success"},
		{"native error", commit, nativeErr, "invalid configuration"},
		{"results error", check, results(check0 + nativeErr), "invalid configuration"},
		{"error without message", commit, results(engine("re0", "<error/>")), "re0: Junos reported"},
		{"engine error overrides success", sync, results(commit0+engine("re1", nativeErr)) + "<ok/>", "re1: invalid configuration"},
		{"warning", commit, results(engine("re0", warning+"<commit-success/>")), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := session(t, tc.body)
			err := tc.op.Call(t.Context(), s)
			if tc.wantErr == "" {
				be.NilErr(t, err)
				return
			}
			be.Nonzero(t, err)
			be.In(t, tc.wantErr, err.Error())
		})
	}
	for _, body := range []string{rpcErr, results(commit0 + engine("re1", rpcErr))} {
		s, _ := session(t, body)
		var errs netconf.RPCErrors
		be.True(t, errors.As(sync.Call(t.Context(), s), &errs))
		be.Equal(t, netconf.ErrOperationFailed, errs[0].Tag)
	}
}
