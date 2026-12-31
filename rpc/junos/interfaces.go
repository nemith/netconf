package junos

import (
	"context"
	"encoding/xml"

	"nemith.io/netconf"
)

// GetInterfaceInformation requests "show interfaces".
type GetInterfaceInformation struct {
	XMLName         xml.Name      `xml:"get-interface-information"`
	Format          Format        `xml:"format,attr,omitempty"`
	RoutingInstance string        `xml:"routing-instance,omitempty"`
	Extensive       netconf.Empty `xml:"extensive,omitempty"`
	Statistics      netconf.Empty `xml:"statistics,omitempty"`
	Media           netconf.Empty `xml:"media,omitempty"`
	Detail          netconf.Empty `xml:"detail,omitempty"`
	Terse           netconf.Empty `xml:"terse,omitempty"`
	Brief           netconf.Empty `xml:"brief,omitempty"`
	Descriptions    netconf.Empty `xml:"descriptions,omitempty"`
	InterfaceName   string        `xml:"interface-name,omitempty"`
}

func (op GetInterfaceInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetInterfaceInformation) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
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

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetInterfaceOpticsDiagnosticsInformation) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

// GetARPTableInformation requests "show arp".
type GetARPTableInformation struct {
	XMLName        xml.Name      `xml:"get-arp-table-information"`
	Format         Format        `xml:"format,attr,omitempty"`
	Hostname       string        `xml:"hostname,omitempty"`
	Interface      string        `xml:"interface,omitempty"`
	NoResolve      netconf.Empty `xml:"no-resolve,omitempty"`
	ExpirationTime netconf.Empty `xml:"expiration-time,omitempty"`
	VPN            string        `xml:"vpn,omitempty"`
	ReferenceCount netconf.Empty `xml:"reference-count,omitempty"`
	State          netconf.Empty `xml:"state,omitempty"`
}

func (op GetARPTableInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetARPTableInformation) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

// GetLLDPNeighborsInformation requests "show lldp neighbors".
type GetLLDPNeighborsInformation struct {
	XMLName xml.Name `xml:"get-lldp-neighbors-information"`
	Format  Format   `xml:"format,attr,omitempty"`
}

func (op GetLLDPNeighborsInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetLLDPNeighborsInformation) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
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

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetLLDPInterfaceNeighbors) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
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

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetLLDPLocalInfo) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

// GetLACPInterfaceInformation requests "show lacp interfaces".
type GetLACPInterfaceInformation struct {
	XMLName       xml.Name      `xml:"get-lacp-interface-information"`
	Format        Format        `xml:"format,attr,omitempty"`
	InterfaceName string        `xml:"interface-name,omitempty"`
	Extensive     netconf.Empty `xml:"extensive,omitempty"`
}

func (op GetLACPInterfaceInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetLACPInterfaceInformation) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

// GetEthernetSwitchingTableInformation requests "show ethernet-switching table".
type GetEthernetSwitchingTableInformation struct {
	XMLName       xml.Name      `xml:"get-ethernet-switching-table-information"`
	Format        Format        `xml:"format,attr,omitempty"`
	Instance      string        `xml:"instance,omitempty"`
	VLANName      string        `xml:"vlan-name,omitempty"`
	LogicalSystem string        `xml:"logical-system,omitempty"`
	VLANID        string        `xml:"vlan-id,omitempty"`
	Address       string        `xml:"address,omitempty"`
	Detail        netconf.Empty `xml:"detail,omitempty"`
	Brief         netconf.Empty `xml:"brief,omitempty"`
	Extensive     netconf.Empty `xml:"extensive,omitempty"`
	Count         netconf.Empty `xml:"count,omitempty"`
	Summary       netconf.Empty `xml:"summary,omitempty"`
}

func (op GetEthernetSwitchingTableInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetEthernetSwitchingTableInformation) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

// GetVLANInformation requests "show vlans".
type GetVLANInformation struct {
	XMLName       xml.Name      `xml:"get-vlan-information"`
	Format        Format        `xml:"format,attr,omitempty"`
	Instance      string        `xml:"instance,omitempty"`
	VLANName      string        `xml:"vlan-name,omitempty"`
	LogicalSystem string        `xml:"logical-system,omitempty"`
	Interface     string        `xml:"interface,omitempty"`
	Detail        netconf.Empty `xml:"detail,omitempty"`
	Brief         netconf.Empty `xml:"brief,omitempty"`
	Extensive     netconf.Empty `xml:"extensive,omitempty"`
}

func (op GetVLANInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetVLANInformation) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}
