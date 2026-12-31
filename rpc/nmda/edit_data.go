package nmda

import (
	"context"
	"encoding/xml"
	"fmt"

	"nemith.io/netconf"
	"nemith.io/netconf/rpc"
	"nemith.io/netconf/rpc/internal/data"
)

// EditData edits a writable datastore (RFC 8526 section 3.1.2).
type EditData struct {
	Datastore Datastore
	// DefaultOperation defaults to merge.
	DefaultOperation rpc.DefaultOperation
	// Config accepts trusted XML as a string or byte slice, a struct whose
	// fields describe the children of <config>, or an [rpc.URL].
	Config any
}

func (op EditData) MarshalXML(e *xml.Encoder, _ xml.StartElement) error {
	if op.Datastore == Operational || op.Datastore == Intended {
		return fmt.Errorf("edit-data: datastore %q is read-only", op.Datastore)
	}
	switch op.DefaultOperation {
	case "", rpc.MergeConfig, rpc.ReplaceConfig, rpc.NoneOperation:
	default:
		return fmt.Errorf("edit-data: invalid default operation %q", op.DefaultOperation)
	}

	return e.Encode(struct {
		XMLName          xml.Name             `xml:"urn:ietf:params:xml:ns:yang:ietf-netconf-nmda edit-data"`
		Datastore        Datastore            `xml:"datastore"`
		DefaultOperation rpc.DefaultOperation `xml:"default-operation,omitempty"`
		Config           editContent          `xml:"config"`
	}{
		Datastore:        op.Datastore,
		DefaultOperation: op.DefaultOperation,
		Config:           editContent{op.Config},
	})
}

type editContent struct{ value any }

func (c editContent) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	if url, ok := c.value.(rpc.URL); ok {
		if url == "" {
			return fmt.Errorf("edit-data: empty URL")
		}
		start.Name = xml.Name{Local: "url"}
		return e.EncodeElement(string(url), start)
	}
	return data.Encode(e, start, c.value)
}

// Call applies the edit and checks for an <ok/> response.
func (op EditData) Call(ctx context.Context, caller netconf.Caller) error {
	var reply netconf.OKReply
	if err := caller.Call(ctx, op, &reply); err != nil {
		return err
	}
	if !reply.OK {
		return fmt.Errorf("edit-data: <ok> not received")
	}
	return nil
}
