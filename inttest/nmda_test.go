//go:build inttest

package inttest

import (
	"encoding/xml"
	"testing"

	"github.com/carlmjohnson/be"
	"nemith.io/netconf"
	"nemith.io/netconf/rpc"
	"nemith.io/netconf/rpc/nmda"
)

func TestROGetData(t *testing.T) {
	requireFlavor(t, "netopeer2")
	forEachVersion(t, func(t *testing.T, capability string) {
		s := setupSSH(t, capability)
		op := nmda.GetData{
			Datastore:    nmda.Operational,
			Filter:       rpc.SubtreeFilter(netconf.RawXML(`<yang-library xmlns="urn:ietf:params:xml:ns:yang:ietf-yang-library"><content-id/></yang-library>`)),
			ConfigFilter: new(false),
			WithOrigin:   true,
		}
		var data struct {
			Library rpc.YANGLibrary `xml:"urn:ietf:params:xml:ns:yang:ietf-yang-library yang-library"`
		}
		be.NilErr(t, op.Decode(rpcContext(t), s, &data))
		be.Nonzero(t, data.Library.ContentID)
	})
}

func TestRWEditData(t *testing.T) {
	requireFlavor(t, "netopeer2")
	forEachVersion(t, func(t *testing.T, capability string) {
		f := setupCandidate(t, capability)
		op := nmda.EditData{Datastore: nmda.Candidate, DefaultOperation: rpc.MergeConfig, Config: netconf.RawXML(f.xml(t, f.after))}
		be.NilErr(t, op.Call(rpcContext(t), f.session))
		defer func() { be.NilErr(t, rpc.DiscardChanges{}.Call(rpcContext(t), f.session)) }()

		read := nmda.GetData{
			Datastore:    nmda.Candidate,
			Filter:       rpc.XPathFilter("/test:marker", map[string]string{"test": f.leaf.Space}),
			WithDefaults: rpc.DefaultsExplicit,
		}
		data, err := read.Call(rpcContext(t), f.session)
		be.NilErr(t, err)
		var marker struct {
			XMLName xml.Name `xml:"urn:nemith:netconf:test marker"`
			Value   string   `xml:",chardata"`
		}
		be.NilErr(t, xml.Unmarshal(data, &marker))
		be.Equal(t, *f.after, marker.Value)
		be.DeepEqual(t, f.before, f.read(t, rpc.Running))
	})
}
