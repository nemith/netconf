// Package junos provides native Junos XML operations over NETCONF.
//
// For example, to run "show interfaces ge-0/0/0 terse" on a NETCONF session:
//
//	op := junos.GetInterfaceInformation{InterfaceName: "ge-0/0/0", Terse: true}
//	data, err := op.Call(ctx, session)
//
// The Call methods on [Command] and Get operations return the XML inside
// <rpc-reply>, including multi-routing-engine results and <output> wrappers.
// To decode directly into a Go struct, use Decode with a pointer to the full reply struct.
//
// The operations use the traditional Junos XML tags. Support varies by
// platform and release. Use "show ... | display xml rpc" on the device to
// inspect the request corresponding to an operational command.
package junos

import (
	"context"
	"encoding/xml"

	"nemith.io/netconf"
)

// Capability is the Junos XML extension advertised in the NETCONF hello.
const Capability = "http://xml.juniper.net/netconf/junos/1.0"

// Format selects the output representation. The zero value leaves the
// choice to the device. FormatSet is specific to configuration retrieval.
type Format string

const (
	FormatXML  Format = "xml"
	FormatText Format = "text"
	FormatJSON Format = "json"
	FormatSet  Format = "set"
)

// Command runs a Junos CLI command. The command is XML-escaped, but the
// device interprets the command itself, including any CLI pipes.
type Command struct {
	XMLName xml.Name `xml:"command"`
	Format  Format   `xml:"format,attr,omitempty"`
	Command string   `xml:",chardata"`
}

// Call returns the raw reply content, even for text and JSON commands.
func (op Command) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op Command) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

func read(ctx context.Context, caller netconf.Caller, op any) ([]byte, error) {
	var reply netconf.RawXML
	if err := caller.Call(ctx, op, &reply); err != nil {
		return nil, err
	}
	return reply, nil
}
