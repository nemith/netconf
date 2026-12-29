package nmda

import (
	"context"
	"encoding/xml"
	"fmt"

	"nemith.io/netconf"
	"nemith.io/netconf/rpc"
)

// GetData retrieves a filtered view of one datastore (RFC 8526 section 3.1.1).
type GetData struct {
	Datastore Datastore
	Filter    rpc.Filter

	// ConfigFilter selects configuration (true), state (false), or both (nil).
	ConfigFilter *bool

	// OriginFilter and NegatedOriginFilter are mutually exclusive and apply
	// only to configuration nodes in the operational datastore.
	OriginFilter        []Origin
	NegatedOriginFilter []Origin

	// MaxDepth counts the selected nodes as level one. Zero means unbounded.
	MaxDepth uint16
	// WithOrigin requests origin annotations from the operational datastore.
	WithOrigin   bool
	WithDefaults rpc.WithDefaultsMode
}

func (op GetData) MarshalXML(e *xml.Encoder, _ xml.StartElement) error {
	if len(op.OriginFilter) > 0 && len(op.NegatedOriginFilter) > 0 {
		return fmt.Errorf("get-data: origin-filter and negated-origin-filter are mutually exclusive")
	}
	if op.Datastore != Operational && (op.WithOrigin || len(op.OriginFilter) > 0 || len(op.NegatedOriginFilter) > 0) {
		return fmt.Errorf("get-data: origin options require the operational datastore")
	}
	switch op.WithDefaults {
	case "", rpc.DefaultsReportAll, rpc.DefaultsReportAllTagged, rpc.DefaultsTrim, rpc.DefaultsExplicit:
	default:
		return fmt.Errorf("get-data: invalid with-defaults mode %q", op.WithDefaults)
	}

	return e.Encode(struct {
		XMLName             xml.Name             `xml:"urn:ietf:params:xml:ns:yang:ietf-netconf-nmda get-data"`
		Datastore           Datastore            `xml:"datastore"`
		Filter              rpc.Filter           `xml:"urn:ietf:params:xml:ns:yang:ietf-netconf-nmda filter,omitempty"`
		ConfigFilter        *bool                `xml:"config-filter,omitempty"`
		OriginFilter        []Origin             `xml:"origin-filter"`
		NegatedOriginFilter []Origin             `xml:"negated-origin-filter"`
		MaxDepth            uint16               `xml:"max-depth,omitempty"`
		WithOrigin          netconf.Empty        `xml:"with-origin,omitempty"`
		WithDefaults        rpc.WithDefaultsMode `xml:"with-defaults,omitempty"`
	}{
		Datastore:           op.Datastore,
		Filter:              op.Filter,
		ConfigFilter:        op.ConfigFilter,
		OriginFilter:        op.OriginFilter,
		NegatedOriginFilter: op.NegatedOriginFilter,
		MaxDepth:            op.MaxDepth,
		WithOrigin:          netconf.Empty(op.WithOrigin),
		WithDefaults:        op.WithDefaults,
	})
}

// Call returns the XML inside <data>, including any origin annotations.
// For namespace declarations on ancestor elements, decode the full reply
// with [netconf.Session.Call] or [netconf.Session.Do].
func (op GetData) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	var raw netconf.RawXML
	if err := op.Decode(ctx, caller, &raw); err != nil {
		return nil, err
	}
	return raw, nil
}

// Decode sends the RPC and decodes the <data> element into dst, a non-nil pointer.
// Its fields describe the children of <data>. Use *netconf.RawXML
// to capture the inner XML instead.
func (op GetData) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, &DataReply{Data: dst})
}
