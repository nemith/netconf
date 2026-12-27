package juniper

import (
	"context"
	"encoding/xml"

	"nemith.io/netconf"
)

// GetSoftwareInformation requests "show version".
type GetSoftwareInformation struct {
	XMLName      xml.Name           `xml:"get-software-information"`
	Format       Format             `xml:"format,attr,omitempty"`
	Brief        netconf.ExtantBool `xml:"brief,omitempty"`
	Detail       netconf.ExtantBool `xml:"detail,omitempty"`
	NoForwarding netconf.ExtantBool `xml:"no-forwarding,omitempty"`
}

func (op GetSoftwareInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetSystemInformation requests "show system information".
type GetSystemInformation struct {
	XMLName xml.Name `xml:"get-system-information"`
	Format  Format   `xml:"format,attr,omitempty"`
}

func (op GetSystemInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetSystemUptimeInformation requests "show system uptime".
type GetSystemUptimeInformation struct {
	XMLName xml.Name `xml:"get-system-uptime-information"`
	Format  Format   `xml:"format,attr,omitempty"`
}

func (op GetSystemUptimeInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetSystemAlarmInformation requests "show system alarms".
type GetSystemAlarmInformation struct {
	XMLName xml.Name `xml:"get-system-alarm-information"`
	Format  Format   `xml:"format,attr,omitempty"`
}

func (op GetSystemAlarmInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetSystemStorage requests "show system storage".
type GetSystemStorage struct {
	XMLName xml.Name           `xml:"get-system-storage"`
	Format  Format             `xml:"format,attr,omitempty"`
	Detail  netconf.ExtantBool `xml:"detail,omitempty"`
}

func (op GetSystemStorage) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetSystemMemoryInformation requests "show system memory".
type GetSystemMemoryInformation struct {
	XMLName xml.Name `xml:"get-system-memory-information"`
	Format  Format   `xml:"format,attr,omitempty"`
}

func (op GetSystemMemoryInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetSystemUsersInformation requests "show system users".
type GetSystemUsersInformation struct {
	XMLName   xml.Name           `xml:"get-system-users-information"`
	Format    Format             `xml:"format,attr,omitempty"`
	NoResolve netconf.ExtantBool `xml:"no-resolve,omitempty"`
}

func (op GetSystemUsersInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetSystemProcessInformation requests "show system processes".
type GetSystemProcessInformation struct {
	XMLName xml.Name           `xml:"get-system-process-information"`
	Format  Format             `xml:"format,attr,omitempty"`
	Detail  netconf.ExtantBool `xml:"detail,omitempty"`
	Wide    netconf.ExtantBool `xml:"wide,omitempty"`
}

func (op GetSystemProcessInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetCommitInformation requests "show system commit".
type GetCommitInformation struct {
	XMLName                      xml.Name           `xml:"get-commit-information"`
	Format                       Format             `xml:"format,attr,omitempty"`
	IncludeConfigurationRevision netconf.ExtantBool `xml:"include-configuration-revision,omitempty"`
}

func (op GetCommitInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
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

// GetNTPAssociationsInformation requests "show ntp associations".
type GetNTPAssociationsInformation struct {
	XMLName   xml.Name           `xml:"get-ntp-associations-information"`
	Format    Format             `xml:"format,attr,omitempty"`
	NoResolve netconf.ExtantBool `xml:"no-resolve,omitempty"`
}

func (op GetNTPAssociationsInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// GetNTPStatusInformation requests "show ntp status".
type GetNTPStatusInformation struct {
	XMLName   xml.Name           `xml:"get-ntp-status-information"`
	Format    Format             `xml:"format,attr,omitempty"`
	NoResolve netconf.ExtantBool `xml:"no-resolve,omitempty"`
}

func (op GetNTPStatusInformation) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}
