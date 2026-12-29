package netconf

import (
	"testing"

	"github.com/carlmjohnson/be"
)

func TestCapabilityLookup(t *testing.T) {
	const base = ":yang-library:1.1"
	const uri = base + "?revision=2019-01-04&content-id=x%2By"
	caps := NewCapabilitySet(uri, CapNetConf11, "urn:test?feature=z", "urn:test?feature=a&feature=b&bad=%XX")
	be.False(t, caps.Has(base))
	be.True(t, caps.Has(uri))
	params, ok := caps.Lookup(base)
	be.True(t, ok)
	be.Equal(t, "x+y", params.Get("content-id"))
	params.Set("revision", "changed")
	params, ok = caps.Lookup(ExpandCapability(base))
	be.True(t, ok)
	be.Equal(t, "2019-01-04", params.Get("revision"))
	params, ok = caps.Lookup(CapNetConf11)
	be.True(t, ok)
	be.Equal(t, 0, len(params))
	params, ok = caps.Lookup("urn:test")
	be.True(t, ok)
	be.DeepEqual(t, []string{"a", "b"}, params["feature"])
	for _, absent := range []string{":yang-library:1", uri, "urn:missing"} {
		_, ok = caps.Lookup(absent)
		be.False(t, ok)
	}
}
