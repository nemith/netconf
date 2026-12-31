package rpc

import (
	"encoding/xml"

	"nemith.io/netconf"
	"nemith.io/netconf/rpc/internal/data"
)

// DataReply decodes the reply to Get or GetConfig, including envelope
// attributes and warnings. Set Data to a non-nil pointer that receives
// the <data> element. Use *netconf.RawXML for its inner XML.
type DataReply struct {
	netconf.RPCReply
	Data any
}

func (r *DataReply) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return data.Decode(d, start, &r.RPCReply, netconf.NetconfNamespace, r.Data)
}
