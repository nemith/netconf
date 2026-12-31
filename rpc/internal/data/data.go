// Package data decodes NETCONF data replies without detaching their XML.
package data

import (
	"encoding/xml"
	"fmt"

	"nemith.io/netconf"
)

// Decode reads the envelope and decodes the expected data element into dst.
func Decode(d *xml.Decoder, start xml.StartElement, reply *netconf.RPCReply, ns string, dst any) error {
	var wire struct {
		netconf.RPCReply
		Payload element `xml:",any"`
	}
	wire.Payload = element{namespace: ns, dst: dst}
	if err := d.DecodeElement(&wire, &start); err != nil {
		return err
	}
	*reply = wire.RPCReply
	if !wire.Payload.seen {
		return fmt.Errorf("<data> not received")
	}
	return nil
}

type element struct {
	namespace string
	dst       any
	seen      bool
}

func (v *element) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	if start.Name != (xml.Name{Space: v.namespace, Local: "data"}) {
		return d.Skip()
	}
	if v.seen {
		return fmt.Errorf("duplicate <data>")
	}
	v.seen = true
	return d.DecodeElement(v.dst, &start)
}
