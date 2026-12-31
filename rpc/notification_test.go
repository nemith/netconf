package rpc

import (
	"testing"
	"time"

	"github.com/carlmjohnson/be"
	"nemith.io/netconf"
)

func TestCreateSubscription_MarshalXML(t *testing.T) {
	tests := []struct {
		name    string
		sub     CreateSubscription
		wantXML string
	}{
		{
			name:    "minimalSubscription",
			sub:     CreateSubscription{},
			wantXML: `<create-subscription xmlns="urn:ietf:params:xml:ns:netconf:notification:1.0"></create-subscription>`,
		},
		{
			name: "withStream",
			sub: CreateSubscription{
				Stream: "NETCONF",
			},
			wantXML: `<create-subscription xmlns="urn:ietf:params:xml:ns:netconf:notification:1.0"><stream>NETCONF</stream></create-subscription>`,
		},
		{
			name: "withFilter",
			sub: CreateSubscription{
				Filter: SubtreeFilter(netconf.RawXML("<interfaces/>")),
			},
			wantXML: `<create-subscription xmlns="urn:ietf:params:xml:ns:netconf:notification:1.0"><filter type="subtree"><interfaces/></filter></create-subscription>`,
		},
		{
			name: "withStartTime",
			sub: func() CreateSubscription {
				t := time.Date(2024, 1, 5, 12, 34, 56, 0, time.UTC)
				return CreateSubscription{
					StartTime: &t,
				}
			}(),
			wantXML: `<create-subscription xmlns="urn:ietf:params:xml:ns:netconf:notification:1.0"><startTime>2024-01-05T12:34:56Z</startTime></create-subscription>`,
		},
		{
			name: "withStartAndStopTime",
			sub: func() CreateSubscription {
				start := time.Date(2024, 1, 5, 12, 0, 0, 0, time.UTC)
				stop := time.Date(2024, 1, 5, 13, 0, 0, 0, time.UTC)
				return CreateSubscription{
					StartTime: &start,
					StopTime:  &stop,
				}
			}(),
			wantXML: `<create-subscription xmlns="urn:ietf:params:xml:ns:netconf:notification:1.0"><startTime>2024-01-05T12:00:00Z</startTime><stopTime>2024-01-05T13:00:00Z</stopTime></create-subscription>`,
		},
		{
			name: "fullSubscription",
			sub: func() CreateSubscription {
				start := time.Date(2024, 1, 5, 12, 0, 0, 0, time.UTC)
				return CreateSubscription{
					Stream:    "NETCONF",
					Filter:    SubtreeFilter(netconf.RawXML("<config/>")),
					StartTime: &start,
				}
			}(),
			wantXML: `<create-subscription xmlns="urn:ietf:params:xml:ns:netconf:notification:1.0"><stream>NETCONF</stream><filter type="subtree"><config/></filter><startTime>2024-01-05T12:00:00Z</startTime></create-subscription>`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkOperationXML(t, tt.sub, tt.wantXML)
		})
	}
}

func TestCreateSubscription_Call(t *testing.T) {
	checkOKCall(t, CreateSubscription{})

	start := time.Date(2024, 1, 5, 14, 0, 0, 0, time.UTC)
	stop := start.Add(-time.Hour)
	t.Run("stopTimeWithoutStartTime", func(t *testing.T) {
		s, tr := mockSession(t, "<ok/>")
		err := CreateSubscription{StopTime: &stop}.Call(t.Context(), s)
		be.Nonzero(t, err)
		be.Equal(t, 1, len(tr.Outputs()))
	})
	t.Run("stopTimeBeforeStartTime", func(t *testing.T) {
		s, tr := mockSession(t, "<ok/>")
		err := CreateSubscription{StartTime: &start, StopTime: &stop}.Call(t.Context(), s)
		be.Nonzero(t, err)
		be.Equal(t, 1, len(tr.Outputs()))
	})
	t.Run("nested rpc-reply", func(t *testing.T) {
		s, _ := mockSession(t, "<rpc-reply>"+rpcErrorReply+"</rpc-reply>")
		be.Nonzero(t, CreateSubscription{}.Call(t.Context(), s))
	})
}
