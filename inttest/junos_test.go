//go:build inttest

package inttest

import (
	"encoding/xml"
	"os"
	"testing"

	"github.com/carlmjohnson/be"
	"nemith.io/netconf"
	"nemith.io/netconf/rpc/junos"
)

func TestROJunosOperational(t *testing.T) {
	if os.Getenv("NETCONF_DUT_FLAVOR") != "cjunosevolved" {
		t.Skip("requires the cJunos Evolved lab")
	}
	forEachVersion(t, func(t *testing.T, capability string) {
		s := setupSSH(t, capability)
		be.True(t, s.ServerCaps().Has(junos.Capability))

		chassis, err := (junos.GetChassisInventory{}).Call(rpcContext(t), s)
		be.NilErr(t, err)
		checkXML(t, chassis)
		be.In(t, "<chassis-inventory", string(chassis))

		var reply struct {
			Names []string `xml:"interface-information>physical-interface>name"`
		}
		op := junos.GetInterfaceInformation{InterfaceName: "lo0", Terse: true}
		be.NilErr(t, s.Call(rpcContext(t), op, &reply))
		be.AllEqual(t, []string{"lo0"}, reply.Names)

		routes, err := (junos.GetRouteSummaryInformation{}).Call(rpcContext(t), s)
		be.NilErr(t, err)
		checkXML(t, routes)
		be.In(t, "<route-summary-information", string(routes))
	})
}

func TestRWJunosPrivateConfiguration(t *testing.T) {
	if os.Getenv("NETCONF_DUT_FLAVOR") != "cjunosevolved" {
		t.Skip("requires the cJunos Evolved lab")
	}
	forEachVersion(t, func(t *testing.T, capability string) {
		s := setupSSH(t, capability)
		hostName := func(database string) string {
			t.Helper()
			op := junos.GetConfiguration{Database: database, Filter: netconf.RawXML("<system><host-name/></system>")}
			data, err := op.Call(rpcContext(t), s)
			be.NilErr(t, err)
			var config struct {
				XMLName xml.Name `xml:"configuration"`
				Name    string   `xml:"system>host-name"`
			}
			be.NilErr(t, xml.Unmarshal(data, &config))
			return config.Name
		}

		before := hostName("committed")
		be.NilErr(t, junos.OpenConfiguration{Private: true}.Call(rpcContext(t), s))
		// Closing the session also discards the private edit if an assertion fails.
		load := junos.LoadConfiguration{Action: "set", Config: "set system host-name netconf-inttest"}
		be.NilErr(t, load.Call(rpcContext(t), s))
		be.Equal(t, "netconf-inttest", hostName(""))
		be.NilErr(t, junos.CommitConfiguration{Check: true}.Call(rpcContext(t), s))
		be.NilErr(t, junos.CloseConfiguration{}.Call(rpcContext(t), s))
		be.Equal(t, before, hostName("committed"))
	})
}
