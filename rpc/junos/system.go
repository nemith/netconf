package junos

import (
	"context"
	"encoding/xml"

	"nemith.io/netconf"
)

// GetSoftwareInformation requests "show version".
type GetSoftwareInformation struct {
	XMLName      xml.Name      `xml:"get-software-information"`
	Format       Format        `xml:"format,attr,omitempty"`
	Brief        netconf.Empty `xml:"brief,omitempty"`
	Detail       netconf.Empty `xml:"detail,omitempty"`
	NoForwarding netconf.Empty `xml:"no-forwarding,omitempty"`
}

func (op GetSoftwareInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetSoftwareInformation) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

// GetSystemInformation requests "show system information".
type GetSystemInformation struct {
	XMLName xml.Name `xml:"get-system-information"`
	Format  Format   `xml:"format,attr,omitempty"`
}

func (op GetSystemInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetSystemInformation) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

// GetSystemUptimeInformation requests "show system uptime".
type GetSystemUptimeInformation struct {
	XMLName xml.Name `xml:"get-system-uptime-information"`
	Format  Format   `xml:"format,attr,omitempty"`
}

func (op GetSystemUptimeInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetSystemUptimeInformation) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

// GetSystemAlarmInformation requests "show system alarms".
type GetSystemAlarmInformation struct {
	XMLName xml.Name `xml:"get-system-alarm-information"`
	Format  Format   `xml:"format,attr,omitempty"`
}

func (op GetSystemAlarmInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetSystemAlarmInformation) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

// GetSystemStorage requests "show system storage".
type GetSystemStorage struct {
	XMLName xml.Name      `xml:"get-system-storage"`
	Format  Format        `xml:"format,attr,omitempty"`
	Detail  netconf.Empty `xml:"detail,omitempty"`
}

func (op GetSystemStorage) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetSystemStorage) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

// GetSystemMemoryInformation requests "show system memory".
type GetSystemMemoryInformation struct {
	XMLName xml.Name `xml:"get-system-memory-information"`
	Format  Format   `xml:"format,attr,omitempty"`
}

func (op GetSystemMemoryInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetSystemMemoryInformation) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

// GetSystemUsersInformation requests "show system users".
type GetSystemUsersInformation struct {
	XMLName   xml.Name      `xml:"get-system-users-information"`
	Format    Format        `xml:"format,attr,omitempty"`
	NoResolve netconf.Empty `xml:"no-resolve,omitempty"`
}

func (op GetSystemUsersInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetSystemUsersInformation) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

// GetSystemProcessInformation requests "show system processes".
type GetSystemProcessInformation struct {
	XMLName xml.Name      `xml:"get-system-process-information"`
	Format  Format        `xml:"format,attr,omitempty"`
	Detail  netconf.Empty `xml:"detail,omitempty"`
	Wide    netconf.Empty `xml:"wide,omitempty"`
}

func (op GetSystemProcessInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetSystemProcessInformation) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

// GetCommitInformation requests "show system commit".
type GetCommitInformation struct {
	XMLName                      xml.Name      `xml:"get-commit-information"`
	Format                       Format        `xml:"format,attr,omitempty"`
	IncludeConfigurationRevision netconf.Empty `xml:"include-configuration-revision,omitempty"`
}

func (op GetCommitInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetCommitInformation) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

// GetRollbackInformation requests "show system rollback".
type GetRollbackInformation struct {
	XMLName  xml.Name `xml:"get-rollback-information"`
	Format   Format   `xml:"format,attr,omitempty"`
	Rollback uint32   `xml:"rollback"`
	Compare  *uint32  `xml:"compare,omitempty"`
}

func (op GetRollbackInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetRollbackInformation) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

// GetNTPAssociationsInformation requests "show ntp associations".
type GetNTPAssociationsInformation struct {
	XMLName   xml.Name      `xml:"get-ntp-associations-information"`
	Format    Format        `xml:"format,attr,omitempty"`
	NoResolve netconf.Empty `xml:"no-resolve,omitempty"`
}

func (op GetNTPAssociationsInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetNTPAssociationsInformation) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

// GetNTPStatusInformation requests "show ntp status".
type GetNTPStatusInformation struct {
	XMLName   xml.Name      `xml:"get-ntp-status-information"`
	Format    Format        `xml:"format,attr,omitempty"`
	NoResolve netconf.Empty `xml:"no-resolve,omitempty"`
}

func (op GetNTPStatusInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetNTPStatusInformation) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}
