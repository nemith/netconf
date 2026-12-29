package junos

import (
	"context"
	"encoding/xml"

	"nemith.io/netconf"
)

// GetChassisInventory requests "show chassis hardware".
type GetChassisInventory struct {
	XMLName   xml.Name      `xml:"get-chassis-inventory"`
	Format    Format        `xml:"format,attr,omitempty"`
	Detail    netconf.Empty `xml:"detail,omitempty"`
	Extensive netconf.Empty `xml:"extensive,omitempty"`
	Models    netconf.Empty `xml:"models,omitempty"`
}

func (op GetChassisInventory) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetChassisInventory) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

// GetAlarmInformation requests "show chassis alarms".
type GetAlarmInformation struct {
	XMLName xml.Name `xml:"get-alarm-information"`
	Format  Format   `xml:"format,attr,omitempty"`
}

func (op GetAlarmInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetAlarmInformation) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

// GetEnvironmentInformation requests "show chassis environment".
type GetEnvironmentInformation struct {
	XMLName   xml.Name      `xml:"get-environment-information"`
	Format    Format        `xml:"format,attr,omitempty"`
	Monitored netconf.Empty `xml:"monitored,omitempty"`
}

func (op GetEnvironmentInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetEnvironmentInformation) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

// GetRouteEngineInformation requests "show chassis routing-engine".
type GetRouteEngineInformation struct {
	XMLName xml.Name `xml:"get-route-engine-information"`
	Format  Format   `xml:"format,attr,omitempty"`
	Slot    *uint32  `xml:"slot,omitempty"`
}

func (op GetRouteEngineInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetRouteEngineInformation) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

// GetFPCInformation requests "show chassis fpc".
type GetFPCInformation struct {
	XMLName xml.Name      `xml:"get-fpc-information"`
	Format  Format        `xml:"format,attr,omitempty"`
	Detail  netconf.Empty `xml:"detail,omitempty"`
	FPCSlot *uint32       `xml:"fpc-slot,omitempty"`
}

func (op GetFPCInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetFPCInformation) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

// GetPICDetail requests "show chassis pic".
type GetPICDetail struct {
	XMLName xml.Name `xml:"get-pic-detail"`
	Format  Format   `xml:"format,attr,omitempty"`
	FPCSlot *uint32  `xml:"fpc-slot,omitempty"`
	PICSlot uint32   `xml:"pic-slot"`
}

func (op GetPICDetail) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetPICDetail) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}
