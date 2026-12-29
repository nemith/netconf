//go:build inttest

package inttest

import (
	"testing"

	"github.com/carlmjohnson/be"
	"nemith.io/netconf/rpc"
)

func TestROGetSchema(t *testing.T) {
	requireFlavor(t, "netopeer2")
	forEachVersion(t, func(t *testing.T, capability string) {
		s := setupSSH(t, capability)
		data, err := (rpc.GetSchema{Identifier: "netconf-test"}).Call(rpcContext(t), s)
		be.NilErr(t, err)
		be.In(t, "module netconf-test", string(data))
	})
}

func TestROGetYANGLibrary(t *testing.T) {
	requireAnyCapability(t, ":yang-library:1.1", ":yang-library:1.0")
	_, modern := dut.caps.Lookup(":yang-library:1.1")
	forEachVersion(t, func(t *testing.T, capability string) {
		s := setupSSH(t, capability)
		lib, err := (rpc.GetYANGLibrary{Legacy: !modern}).Call(rpcContext(t), s)
		be.NilErr(t, err)
		be.Nonzero(t, lib.ContentID)
		be.Nonzero(t, len(lib.ModuleSets))
	})
}
