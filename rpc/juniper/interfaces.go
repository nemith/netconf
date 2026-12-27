package juniper

import (
	"context"
	"encoding/xml"

	"nemith.io/netconf"
)

// GetInterfaceInformation requests "show interfaces".
type GetInterfaceInformation struct {
	XMLName         xml.Name           `xml:"get-interface-information"`
	Format          Format             `xml:"format,attr,omitempty"`
	RoutingInstance string             `xml:"routing-instance,omitempty"`
	Extensive       netconf.ExtantBool `xml:"extensive,omitempty"`
	Statistics      netconf.ExtantBool `xml:"statistics,omitempty"`
	Media           netconf.ExtantBool `xml:"media,omitempty"`
	Detail          netconf.ExtantBool `xml:"detail,omitempty"`
	Terse           netconf.ExtantBool `xml:"terse,omitempty"`
	Brief           netconf.ExtantBool `xml:"brief,omitempty"`
	Descriptions    netconf.ExtantBool `xml:"descriptions,omitempty"`
	InterfaceName   string             `xml:"interface-name,omitempty"`
}

func (op GetInterfaceInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetInterfaceOpticsDiagnosticsInformation requests "show interfaces diagnostics optics".
type GetInterfaceOpticsDiagnosticsInformation struct {
	XMLName       xml.Name `xml:"get-interface-optics-diagnostics-information"`
	Format        Format   `xml:"format,attr,omitempty"`
	InterfaceName string   `xml:"interface-name,omitempty"`
}

func (op GetInterfaceOpticsDiagnosticsInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetARPTableInformation requests "show arp".
type GetARPTableInformation struct {
	XMLName        xml.Name           `xml:"get-arp-table-information"`
	Format         Format             `xml:"format,attr,omitempty"`
	Hostname       string             `xml:"hostname,omitempty"`
	Interface      string             `xml:"interface,omitempty"`
	NoResolve      netconf.ExtantBool `xml:"no-resolve,omitempty"`
	ExpirationTime netconf.ExtantBool `xml:"expiration-time,omitempty"`
	VPN            string             `xml:"vpn,omitempty"`
	ReferenceCount netconf.ExtantBool `xml:"reference-count,omitempty"`
	State          netconf.ExtantBool `xml:"state,omitempty"`
}

func (op GetARPTableInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetLLDPNeighborsInformation requests "show lldp neighbors".
type GetLLDPNeighborsInformation struct {
	XMLName xml.Name `xml:"get-lldp-neighbors-information"`
	Format  Format   `xml:"format,attr,omitempty"`
}

func (op GetLLDPNeighborsInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetLLDPInterfaceNeighbors requests "show lldp neighbors interface".
type GetLLDPInterfaceNeighbors struct {
	XMLName         xml.Name `xml:"get-lldp-interface-neighbors"`
	Format          Format   `xml:"format,attr,omitempty"`
	InterfaceDevice string   `xml:"interface-device,omitempty"`
}

func (op GetLLDPInterfaceNeighbors) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetLLDPLocalInfo requests "show lldp local-information".
type GetLLDPLocalInfo struct {
	XMLName   xml.Name `xml:"get-lldp-local-info"`
	Format    Format   `xml:"format,attr,omitempty"`
	Interface string   `xml:"interface,omitempty"`
}

func (op GetLLDPLocalInfo) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetLACPInterfaceInformation requests "show lacp interfaces".
type GetLACPInterfaceInformation struct {
	XMLName       xml.Name           `xml:"get-lacp-interface-information"`
	Format        Format             `xml:"format,attr,omitempty"`
	InterfaceName string             `xml:"interface-name,omitempty"`
	Extensive     netconf.ExtantBool `xml:"extensive,omitempty"`
}

func (op GetLACPInterfaceInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetEthernetSwitchingTableInformation requests "show ethernet-switching table".
type GetEthernetSwitchingTableInformation struct {
	XMLName       xml.Name           `xml:"get-ethernet-switching-table-information"`
	Format        Format             `xml:"format,attr,omitempty"`
	Instance      string             `xml:"instance,omitempty"`
	VLANName      string             `xml:"vlan-name,omitempty"`
	LogicalSystem string             `xml:"logical-system,omitempty"`
	VLANID        string             `xml:"vlan-id,omitempty"`
	Address       string             `xml:"address,omitempty"`
	Detail        netconf.ExtantBool `xml:"detail,omitempty"`
	Brief         netconf.ExtantBool `xml:"brief,omitempty"`
	Extensive     netconf.ExtantBool `xml:"extensive,omitempty"`
	Count         netconf.ExtantBool `xml:"count,omitempty"`
	Summary       netconf.ExtantBool `xml:"summary,omitempty"`
}

func (op GetEthernetSwitchingTableInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetVLANInformation requests "show vlans".
type GetVLANInformation struct {
	XMLName       xml.Name           `xml:"get-vlan-information"`
	Format        Format             `xml:"format,attr,omitempty"`
	Instance      string             `xml:"instance,omitempty"`
	VLANName      string             `xml:"vlan-name,omitempty"`
	LogicalSystem string             `xml:"logical-system,omitempty"`
	Interface     string             `xml:"interface,omitempty"`
	Detail        netconf.ExtantBool `xml:"detail,omitempty"`
	Brief         netconf.ExtantBool `xml:"brief,omitempty"`
	Extensive     netconf.ExtantBool `xml:"extensive,omitempty"`
}

func (op GetVLANInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}
