package junos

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

func checkXML[T any](t *testing.T, op T, want string) {
	t.Helper()
	for _, v := range []any{op, &op} {
		data, err := xml.Marshal(v)
		be.NilErr(t, err)
		be.Equal(t, want, string(data))
		data, err = xml.Marshal(netconf.NewRPC(v))
		be.NilErr(t, err)
		be.Equal(t, `<rpc xmlns="urn:ietf:params:xml:ns:netconf:base:1.0" message-id="">`+want+"</rpc>", string(data))
	}
}

func TestOperationalXML(t *testing.T) {
	checkXML(t, Command{Format: FormatText, Command: "show interfaces | match <up> & down"}, `<command format="text">show interfaces | match &lt;up&gt; &amp; down</command>`)
	checkXML(t, GetInterfaceInformation{Terse: true, InterfaceName: "ae0.0"}, `<get-interface-information><terse></terse><interface-name>ae0.0</interface-name></get-interface-information>`)
	checkXML(t, GetChassisInventory{Detail: true}, `<get-chassis-inventory><detail></detail></get-chassis-inventory>`)
	checkXML(t, GetRouteInformation{Destination: "192.0.2.0/24", Exact: true, Table: "inet.0"}, `<get-route-information><destination>192.0.2.0/24</destination><exact></exact><table>inet.0</table></get-route-information>`)
	checkXML(t, GetBGPNeighborInformation{Instance: "a&b", NeighborAddress: "2001:db8::1"}, `<get-bgp-neighbor-information><instance>a&amp;b</instance><neighbor-address>2001:db8::1</neighbor-address></get-bgp-neighbor-information>`)
	checkXML(t, GetFPCInformation{FPCSlot: new(uint32(0))}, `<get-fpc-information><fpc-slot>0</fpc-slot></get-fpc-information>`)
	checkXML(t, GetRollbackInformation{Rollback: 1, Compare: new(uint32(0))}, `<get-rollback-information><rollback>1</rollback><compare>0</compare></get-rollback-information>`)
}

const rpcErr = `<rpc-error><error-type>application</error-type><error-tag>operation-failed</error-tag><error-severity>error</error-severity><error-message>operation failed</error-message></rpc-error>`

func session(t *testing.T, body string) (*netconf.Session, *testutil.Transport) {
	t.Helper()
	tr := testutil.NewTransport(func(req string) []string {
		if strings.Contains(req, "<hello") {
			return []string{`<hello xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><capabilities><capability>urn:ietf:params:netconf:base:1.0</capability><capability>` + Capability + `</capability></capabilities><session-id>42</session-id></hello>`}
		}
		id := testutil.ExtractMessageID(req)
		if strings.Contains(req, "<close-session") {
			return []string{testutil.OKReply(id)}
		}
		return []string{testutil.Reply(id, body)}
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

func TestRead(t *testing.T) {
	type operation interface {
		Decode(context.Context, netconf.Caller, any) error
		Call(context.Context, netconf.Caller) ([]byte, error)
	}
	const body = `<information xmlns="http://xml.juniper.net/junos/24.4R2/junos">a &amp; b</information><output>second</output>`
	s, tr := session(t, body)
	for _, tc := range []struct {
		op   operation
		name string
	}{
		{Command{Command: "show version"}, "command"},
		{GetConfiguration{}, "get-configuration"},
		{GetSoftwareInformation{}, "get-software-information"},
		{GetSystemInformation{}, "get-system-information"},
		{GetSystemUptimeInformation{}, "get-system-uptime-information"},
		{GetSystemAlarmInformation{}, "get-system-alarm-information"},
		{GetSystemStorage{}, "get-system-storage"},
		{GetSystemMemoryInformation{}, "get-system-memory-information"},
		{GetSystemUsersInformation{}, "get-system-users-information"},
		{GetSystemProcessInformation{}, "get-system-process-information"},
		{GetCommitInformation{}, "get-commit-information"},
		{GetRollbackInformation{}, "get-rollback-information"},
		{GetNTPAssociationsInformation{}, "get-ntp-associations-information"},
		{GetNTPStatusInformation{}, "get-ntp-status-information"},
		{GetChassisInventory{}, "get-chassis-inventory"},
		{GetAlarmInformation{}, "get-alarm-information"},
		{GetEnvironmentInformation{}, "get-environment-information"},
		{GetRouteEngineInformation{}, "get-route-engine-information"},
		{GetFPCInformation{}, "get-fpc-information"},
		{GetPICDetail{}, "get-pic-detail"},
		{GetInterfaceInformation{}, "get-interface-information"},
		{GetInterfaceOpticsDiagnosticsInformation{}, "get-interface-optics-diagnostics-information"},
		{GetARPTableInformation{}, "get-arp-table-information"},
		{GetLLDPNeighborsInformation{}, "get-lldp-neighbors-information"},
		{GetLLDPInterfaceNeighbors{}, "get-lldp-interface-neighbors"},
		{GetLLDPLocalInfo{}, "get-lldp-local-info"},
		{GetLACPInterfaceInformation{}, "get-lacp-interface-information"},
		{GetEthernetSwitchingTableInformation{}, "get-ethernet-switching-table-information"},
		{GetVLANInformation{}, "get-vlan-information"},
		{GetRouteInformation{}, "get-route-information"},
		{GetRouteSummaryInformation{}, "get-route-summary-information"},
		{GetInstanceInformation{}, "get-instance-information"},
		{GetBGPSummaryInformation{}, "get-bgp-summary-information"},
		{GetBGPNeighborInformation{}, "get-bgp-neighbor-information"},
		{GetBGPGroupInformation{}, "get-bgp-group-information"},
		{GetOSPFOverviewInformation{}, "get-ospf-overview-information"},
		{GetOSPFNeighborInformation{}, "get-ospf-neighbor-information"},
		{GetOSPFInterfaceInformation{}, "get-ospf-interface-information"},
		{GetISISAdjacencyInformation{}, "get-isis-adjacency-information"},
		{GetISISInterfaceInformation{}, "get-isis-interface-information"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := tc.op.Call(t.Context(), s)
			be.NilErr(t, err)
			be.Equal(t, body, string(data))
			var reply struct {
				Output string `xml:"output"`
			}
			be.NilErr(t, tc.op.Decode(t.Context(), s, &reply))
			be.Equal(t, "second", reply.Output)
			requests := tr.Outputs()
			var rpc struct {
				Op xml.Name `xml:",any"`
			}
			be.NilErr(t, xml.Unmarshal([]byte(requests[len(requests)-1]), &rpc))
			be.Equal(t, tc.name, rpc.Op.Local)
		})
	}
	s, _ = session(t, rpcErr)
	data, err := (GetSystemInformation{}).Call(t.Context(), s)
	be.Zero(t, len(data))
	var errs netconf.RPCErrors
	be.True(t, errors.As(err, &errs))
}
