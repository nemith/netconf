package rpc

import (
	"context"
	"encoding/xml"
	"fmt"
	"strings"

	"nemith.io/netconf"
)

// GetSchema retrieves a schema advertised under /netconf-state/schemas
// (RFC 6022 section 3.1). Version is typically a YANG revision date.
// The server defaults to YANG when Format is omitted.
type GetSchema struct {
	Identifier string
	Version    string
	Format     string
}

func (op GetSchema) MarshalXML(e *xml.Encoder, _ xml.StartElement) error {
	if strings.TrimSpace(op.Identifier) == "" {
		return fmt.Errorf("get-schema: missing identifier")
	}
	return e.Encode(struct {
		XMLName    xml.Name `xml:"urn:ietf:params:xml:ns:yang:ietf-netconf-monitoring get-schema"`
		Identifier string   `xml:"identifier"`
		Version    string   `xml:"version,omitempty"`
		Format     string   `xml:"format,omitempty"`
	}{Identifier: op.Identifier, Version: op.Version, Format: op.Format})
}

// Call returns decoded schema text or the inner XML for XML schemas such
// as YIN. Inherited namespace declarations require decoding the full reply.
func (op GetSchema) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	var reply struct {
		Data *struct {
			Text     []byte     `xml:",chardata"`
			XML      []byte     `xml:",innerxml"`
			Children []struct{} `xml:",any"`
		} `xml:"urn:ietf:params:xml:ns:yang:ietf-netconf-monitoring data"`
	}
	if err := caller.Call(ctx, op, &reply); err != nil {
		return nil, err
	}
	if reply.Data == nil {
		return nil, fmt.Errorf("get-schema: <data> not received")
	}
	if len(reply.Data.Children) > 0 {
		return reply.Data.XML, nil
	}
	return reply.Data.Text, nil
}
