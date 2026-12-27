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
	Filter    Filter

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
		Filter              Filter               `xml:",omitempty"`
		ConfigFilter        *bool                `xml:"config-filter,omitempty"`
		OriginFilter        []Origin             `xml:"origin-filter"`
		NegatedOriginFilter []Origin             `xml:"negated-origin-filter"`
		MaxDepth            uint16               `xml:"max-depth,omitempty"`
		WithOrigin          netconf.ExtantBool   `xml:"with-origin,omitempty"`
		WithDefaults        rpc.WithDefaultsMode `xml:"with-defaults,omitempty"`
	}{
		Datastore:           op.Datastore,
		Filter:              op.Filter,
		ConfigFilter:        op.ConfigFilter,
		OriginFilter:        op.OriginFilter,
		NegatedOriginFilter: op.NegatedOriginFilter,
		MaxDepth:            op.MaxDepth,
		WithOrigin:          netconf.ExtantBool(op.WithOrigin),
		WithDefaults:        op.WithDefaults,
	})
}

// Call returns the XML inside <data>, including any origin annotations.
// For namespace declarations on ancestor elements, decode the full reply
// with [netconf.Session.Call] or [netconf.Session.Do].
func (op GetData) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	var reply struct {
		Data *netconf.RawXML `xml:"urn:ietf:params:xml:ns:yang:ietf-netconf-nmda data"`
	}
	if err := caller.Call(ctx, op, &reply); err != nil {
		return nil, err
	}
	if reply.Data == nil {
		return nil, fmt.Errorf("get-data: <data> not received")
	}
	return *reply.Data, nil
}
