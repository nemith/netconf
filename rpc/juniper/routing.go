package juniper

import (
	"context"
	"encoding/xml"

	"nemith.io/netconf"
)

// GetRouteInformation requests "show route".
type GetRouteInformation struct {
	XMLName       xml.Name           `xml:"get-route-information"`
	Format        Format             `xml:"format,attr,omitempty"`
	Destination   string             `xml:"destination,omitempty"`
	Terse         netconf.ExtantBool `xml:"terse,omitempty"`
	Brief         netconf.ExtantBool `xml:"brief,omitempty"`
	Detail        netconf.ExtantBool `xml:"detail,omitempty"`
	Extensive     netconf.ExtantBool `xml:"extensive,omitempty"`
	Exact         netconf.ExtantBool `xml:"exact,omitempty"`
	Table         string             `xml:"table,omitempty"`
	ActivePath    netconf.ExtantBool `xml:"active-path,omitempty"`
	Protocol      string             `xml:"protocol,omitempty"`
	Hidden        netconf.ExtantBool `xml:"hidden,omitempty"`
	LogicalSystem string             `xml:"logical-system,omitempty"`
}

func (op GetRouteInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetRouteSummaryInformation requests "show route summary".
type GetRouteSummaryInformation struct {
	XMLName       xml.Name `xml:"get-route-summary-information"`
	Format        Format   `xml:"format,attr,omitempty"`
	Table         string   `xml:"table,omitempty"`
	LogicalSystem string   `xml:"logical-system,omitempty"`
}

func (op GetRouteSummaryInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetInstanceInformation requests "show route instance".
type GetInstanceInformation struct {
	XMLName       xml.Name           `xml:"get-instance-information"`
	Format        Format             `xml:"format,attr,omitempty"`
	Summary       netconf.ExtantBool `xml:"summary,omitempty"`
	Detail        netconf.ExtantBool `xml:"detail,omitempty"`
	InstanceName  string             `xml:"instance-name,omitempty"`
	Table         string             `xml:"table,omitempty"`
	LogicalSystem string             `xml:"logical-system,omitempty"`
}

func (op GetInstanceInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetBGPSummaryInformation requests "show bgp summary".
type GetBGPSummaryInformation struct {
	XMLName       xml.Name `xml:"get-bgp-summary-information"`
	Format        Format   `xml:"format,attr,omitempty"`
	LogicalSystem string   `xml:"logical-system,omitempty"`
	Group         string   `xml:"group,omitempty"`
	ExactInstance string   `xml:"exact-instance,omitempty"`
	Instance      string   `xml:"instance,omitempty"`
}

func (op GetBGPSummaryInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetBGPNeighborInformation requests "show bgp neighbor".
type GetBGPNeighborInformation struct {
	XMLName         xml.Name `xml:"get-bgp-neighbor-information"`
	Format          Format   `xml:"format,attr,omitempty"`
	LogicalSystem   string   `xml:"logical-system,omitempty"`
	ExactInstance   string   `xml:"exact-instance,omitempty"`
	Instance        string   `xml:"instance,omitempty"`
	NeighborAddress string   `xml:"neighbor-address,omitempty"`
}

func (op GetBGPNeighborInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetBGPGroupInformation requests "show bgp group".
type GetBGPGroupInformation struct {
	XMLName       xml.Name           `xml:"get-bgp-group-information"`
	Format        Format             `xml:"format,attr,omitempty"`
	LogicalSystem string             `xml:"logical-system,omitempty"`
	Summary       netconf.ExtantBool `xml:"summary,omitempty"`
	ExactInstance string             `xml:"exact-instance,omitempty"`
	Instance      string             `xml:"instance,omitempty"`
	GroupName     string             `xml:"group-name,omitempty"`
}

func (op GetBGPGroupInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetOSPFOverviewInformation requests "show ospf overview".
type GetOSPFOverviewInformation struct {
	XMLName       xml.Name           `xml:"get-ospf-overview-information"`
	Format        Format             `xml:"format,attr,omitempty"`
	LogicalSystem string             `xml:"logical-system,omitempty"`
	IGPInstance   string             `xml:"igp-instance,omitempty"`
	Brief         netconf.ExtantBool `xml:"brief,omitempty"`
	Extensive     netconf.ExtantBool `xml:"extensive,omitempty"`
	Instance      string             `xml:"instance,omitempty"`
}

func (op GetOSPFOverviewInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetOSPFNeighborInformation requests "show ospf neighbor".
type GetOSPFNeighborInformation struct {
	XMLName       xml.Name           `xml:"get-ospf-neighbor-information"`
	Format        Format             `xml:"format,attr,omitempty"`
	LogicalSystem string             `xml:"logical-system,omitempty"`
	IGPInstance   string             `xml:"igp-instance,omitempty"`
	Brief         netconf.ExtantBool `xml:"brief,omitempty"`
	Detail        netconf.ExtantBool `xml:"detail,omitempty"`
	Extensive     netconf.ExtantBool `xml:"extensive,omitempty"`
	Interface     string             `xml:"interface,omitempty"`
	Area          string             `xml:"area,omitempty"`
	Neighbor      string             `xml:"neighbor,omitempty"`
	Instance      string             `xml:"instance,omitempty"`
}

func (op GetOSPFNeighborInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetOSPFInterfaceInformation requests "show ospf interface".
type GetOSPFInterfaceInformation struct {
	XMLName       xml.Name           `xml:"get-ospf-interface-information"`
	Format        Format             `xml:"format,attr,omitempty"`
	LogicalSystem string             `xml:"logical-system,omitempty"`
	IGPInstance   string             `xml:"igp-instance,omitempty"`
	Brief         netconf.ExtantBool `xml:"brief,omitempty"`
	Detail        netconf.ExtantBool `xml:"detail,omitempty"`
	Extensive     netconf.ExtantBool `xml:"extensive,omitempty"`
	InterfaceName string             `xml:"interface-name,omitempty"`
	Area          string             `xml:"area,omitempty"`
	Instance      string             `xml:"instance,omitempty"`
}

func (op GetOSPFInterfaceInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetISISAdjacencyInformation requests "show isis adjacency".
type GetISISAdjacencyInformation struct {
	XMLName       xml.Name           `xml:"get-isis-adjacency-information"`
	Format        Format             `xml:"format,attr,omitempty"`
	LogicalSystem string             `xml:"logical-system,omitempty"`
	IGPInstance   string             `xml:"igp-instance,omitempty"`
	Brief         netconf.ExtantBool `xml:"brief,omitempty"`
	Detail        netconf.ExtantBool `xml:"detail,omitempty"`
	Extensive     netconf.ExtantBool `xml:"extensive,omitempty"`
	Instance      string             `xml:"instance,omitempty"`
	SystemID      string             `xml:"system-id,omitempty"`
}

func (op GetISISAdjacencyInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetISISInterfaceInformation requests "show isis interface".
type GetISISInterfaceInformation struct {
	XMLName       xml.Name           `xml:"get-isis-interface-information"`
	Format        Format             `xml:"format,attr,omitempty"`
	LogicalSystem string             `xml:"logical-system,omitempty"`
	IGPInstance   string             `xml:"igp-instance,omitempty"`
	Brief         netconf.ExtantBool `xml:"brief,omitempty"`
	Detail        netconf.ExtantBool `xml:"detail,omitempty"`
	Extensive     netconf.ExtantBool `xml:"extensive,omitempty"`
	Instance      string             `xml:"instance,omitempty"`
	InterfaceName string             `xml:"interface-name,omitempty"`
}

func (op GetISISInterfaceInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}
