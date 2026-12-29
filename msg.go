package netconf

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

// RPC maps the xml value of <rpc> in RFC6241
type RPC struct {
	XMLName xml.Name `xml:"urn:ietf:params:xml:ns:netconf:base:1.0 rpc"`

	// Managed by the session.  Will be overwritten when sent on the wire.
	MessageID string `xml:"message-id,attr"`

	// User-defined attributes (e.g. xmlns:ex="...").  Per RFC6241 sec 7.3, these
	// must be preserved and reflected in the associated <rpc-reply>.
	Attributes []xml.Attr `xml:",attr"`

	// The inner XML of the RPC message (e.g. <get-config>, <edit-config>)
	Operation any `xml:",innerxml"` // The operation payload (e.g. <get-config>)
}

// RPCOption represents an option that can be passed to NewRPC to customize the
// created RPC message.
type RPCOption interface {
	apply(*RPC)
}

type attributesOpt []xml.Attr

func (o attributesOpt) apply(rpc *RPC) {
	rpc.Attributes = append(rpc.Attributes, o...)
}

// WithAttributes adds the given XML attributes to be added to the <rpc>
// element.  NETCONF servers are required to reflect these attributes in the
// associated <rpc-reply>.
func WithAttributes(attrs ...xml.Attr) RPCOption { return attributesOpt(attrs) }

// NewRPC creates a new RPC message with the given operation as the body.
func NewRPC(op any, opts ...RPCOption) *RPC {
	rpc := &RPC{
		Operation: op,
	}
	for _, opt := range opts {
		opt.apply(rpc)
	}
	return rpc
}

// Clone does a shallow copy of the RPC.  Operation is not deeply copied.
func (r *RPC) Clone() *RPC {
	return &RPC{
		MessageID:  r.MessageID,
		Attributes: slices.Clone(r.Attributes),
		Operation:  r.Operation,
	}
}

// Empty represents the YANG empty type (RFC 7950, Section 9.11).
// A true value emits an empty XML element. A false value omits it.
// Decoding a present element sets the value to true.
type Empty bool

func (b Empty) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	if !b {
		return nil
	}
	return e.EncodeElement(struct{}{}, start)
}

func (b *Empty) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	*b = true
	return d.Skip()
}

// OKReply is the response to an RPC that signals success with <ok/>.
type OKReply struct {
	RPCReply
	OK Empty `xml:"ok"`
}

// RPCReply maps the xml value of <rpc-reply> in RFC6241.
type RPCReply struct {
	XMLName xml.Name `xml:"urn:ietf:params:xml:ns:netconf:base:1.0 rpc-reply"`

	// The unqualified message-id must match that of the associated <rpc>.
	// Use Session.Call or Message.Decode to distinguish it from namespaced
	// attributes with the same local name when decoding a reply.
	MessageID string `xml:"message-id,attr"`

	// Attributes contains unmatched <rpc-reply> attributes, excluding
	// namespace declarations. Use [Session.Do] and [Message.Attributes]
	// for the full list.
	Attributes RPCReplyAttributes `xml:",any,attr"`

	RPCErrors RPCErrors `xml:"rpc-error,omitempty"`
}

// RPCReplyAttributes holds additional XML attributes on an <rpc-reply>.
type RPCReplyAttributes []xml.Attr

// UnmarshalXMLAttr skips namespace declarations because encoding/xml
// generates them from the element and attribute names when marshaling.
func (a *RPCReplyAttributes) UnmarshalXMLAttr(attr xml.Attr) error {
	if attr.Name.Space == "xmlns" || attr.Name == (xml.Name{Local: "xmlns"}) {
		return nil
	}
	*a = append(*a, attr)
	return nil
}

// Err returns every entry that isn't a warning as RPCErrors, or nil if there are
// none. An entry with a missing or unknown severity counts as an error. Err
// leaves RPCErrors unchanged, including any warnings.
func (r *RPCReply) Err() error {
	var errs RPCErrors
	for _, err := range r.RPCErrors {
		severity := strings.TrimSpace(string(err.Severity))
		if ErrSeverity(severity) != SevWarning {
			errs = append(errs, err)
		}
	}
	if len(errs) == 0 {
		return nil
	}
	return errs
}

// Error types, severities, and tags as defined in RFC6241 sec 6.4.1
type ErrSeverity string

const (
	SevError   ErrSeverity = "error"
	SevWarning ErrSeverity = "warning"
)

// ErrType represents the error-type of a NETCONF RPC error.
type ErrType string

const (
	ErrTypeTransport ErrType = "transport"
	ErrTypeRPC       ErrType = "rpc"
	ErrTypeProtocol  ErrType = "protocol"
	ErrTypeApp       ErrType = "application"
)

// ErrTag represents the error-tag of a NETCONF RPC error.
type ErrTag string

const (
	ErrInUse                 ErrTag = "in-use"
	ErrInvalidValue          ErrTag = "invalid-value"
	ErrTooBig                ErrTag = "too-big"
	ErrMissingAttribute      ErrTag = "missing-attribute"
	ErrBadAttribute          ErrTag = "bad-attribute"
	ErrUnknownAttribute      ErrTag = "unknown-attribute"
	ErrMissingElement        ErrTag = "missing-element"
	ErrBadElement            ErrTag = "bad-element"
	ErrUnknownElement        ErrTag = "unknown-element"
	ErrUnknownNamespace      ErrTag = "unknown-namespace"
	ErrAccesDenied           ErrTag = "access-denied"
	ErrLockDenied            ErrTag = "lock-denied"
	ErrResourceDenied        ErrTag = "resource-denied"
	ErrRollbackFailed        ErrTag = "rollback-failed"
	ErrDataExists            ErrTag = "data-exists"
	ErrDataMissing           ErrTag = "data-missing"
	ErrOperationNotSupported ErrTag = "operation-not-supported"
	ErrOperationFailed       ErrTag = "operation-failed"
	ErrPartialOperation      ErrTag = "partial-operation"
	ErrMalformedMessage      ErrTag = "malformed-message"
)

// RPCError maps the xml value of <rpc-error> in RFC6241 sec 6.4.1.
type RPCError struct {
	Type     ErrType     `xml:"error-type"`
	Tag      ErrTag      `xml:"error-tag"`
	Severity ErrSeverity `xml:"error-severity"`
	AppTag   string      `xml:"error-app-tag,omitempty"`
	Path     string      `xml:"error-path,omitempty"`
	Message  string      `xml:"error-message,omitempty"`
	Info     RawXML      `xml:"error-info,omitempty"`
}

func (e RPCError) Error() string {
	return fmt.Sprintf("netconf error: %s %s: %s", e.Type, e.Tag, e.Message)
}

// RPCErrors represents a list of RPCError returned from a NETCONF rpc-reply.
type RPCErrors []RPCError

// Filter returns a new RPCErrors slice containing only errors with the given
// severity.
func (errs RPCErrors) Filter(severity ErrSeverity) RPCErrors {
	if len(errs) == 0 {
		return nil
	}

	filteredErrs := make(RPCErrors, 0, len(errs))
	for _, err := range errs {
		if err.Severity != severity {
			continue
		}
		filteredErrs = append(filteredErrs, err)
	}
	return filteredErrs
}

func (errs RPCErrors) Error() string {
	if len(errs) == 0 {
		return ""
	}

	if len(errs) == 1 {
		return errs[0].Error()
	}

	var sb strings.Builder
	sb.WriteString("multiple netconf errors:\n")
	for i, err := range errs {
		if i > 0 {
			sb.WriteRune('\n')
		}
		sb.WriteString(err.Error())
	}
	return sb.String()
}

func (errs RPCErrors) Unwrap() error {
	if len(errs) == 0 {
		return nil
	}
	if len(errs) == 1 {
		return errs[0]
	}

	unboxedErrs := make([]error, len(errs))
	for i, err := range errs {
		unboxedErrs[i] = err
	}
	return errors.Join(unboxedErrs...)
}

// Notification maps the xml value of <notification> in RFC5277
type Notification struct {
	XMLName   xml.Name  `xml:"urn:ietf:params:xml:ns:netconf:notification:1.0 notification"`
	EventTime time.Time `xml:"eventTime"`
}

// Hello maps the xml value of the <hello> message in RFC6241 sec 3.3.
type Hello struct {
	XMLName      xml.Name `xml:"urn:ietf:params:xml:ns:netconf:base:1.0 hello"`
	SessionID    uint64   `xml:"session-id,omitempty"`
	Capabilities []string `xml:"capabilities>capability"`
}

// Message is a streaming RPC reply or notification. Call [Message.Close]
// or [Message.Decode] to let the session process the next message.
//
// The size of a message is not limited. See [Session.Do] for how to protect
// against a server that sends too much.
type Message struct {
	// Attributes contains all attributes on the opening <rpc-reply> or
	// <notification> tag in wire order, including namespace declarations.
	Attributes []xml.Attr

	reader    *msgReader
	messageID *string // cached message-id attribute
}

// MessageID returns the message-id attribute from the rpc-reply envelope.  If
// the message doesn't have a message-id attribute (for example it is a
// notification), an empty string is returned.
func (d *Message) MessageID() string {
	// check for a cached value first
	if d.messageID != nil {
		return *d.messageID
	}

	return getMessageID(d.Attributes)
}

func (d *Message) Read(p []byte) (n int, err error) {
	if d.reader == nil {
		return 0, io.EOF
	}
	return d.reader.Read(p)
}

// Close reads and discards the rest of the message so the session can be used
// for the next one. For a large message that can take a while, and if the
// server never ends the message Close blocks until the session is closed. To
// give up on an RPC reply without reading the rest, cancel the context passed to
// [Session.Do] first, which closes the session.
//
// For RPC replies, Close can interrupt a concurrent Read by closing the
// session. Reading a message that was closed before its end returns an error.
// Close is safe to call repeatedly.
func (d *Message) Close() error {
	if d.reader == nil {
		return nil
	}
	return d.reader.Close()
}

// Decode will decode the response XML into the provided value v and then close
// the message releasing the session to process new messages.
//
// Decode does not limit the size of the message, and can use several times that
// size in memory. [WithMaxReplySize] has no effect on it. Use [Session.Call] for
// a limited reply, or see [Session.Do] for how to limit the read yourself.
func (d *Message) Decode(v any) (err error) {
	defer func() {
		// A canceled read and the final drain can report the same error.
		if closeErr := d.Close(); closeErr != nil && !errors.Is(err, closeErr) {
			err = errors.Join(err, closeErr)
		}
	}()

	if err := decodeMessage(d, v); err != nil {
		return fmt.Errorf("failed to decode response: %w", err)
	}

	return err
}

func decodeMessage(r io.Reader, v any) error {
	dec := xml.NewDecoder(r)
	start, err := startElement(dec)
	if err != nil {
		return err
	}
	if start.Name == (xml.Name{Space: NetconfNamespace, Local: "rpc-reply"}) {
		// encoding/xml matches a field tagged "message-id,attr" in any
		// namespace and keeps the last value. Put the unqualified ID last
		// among its namesakes without dropping any extension attributes.
		id := -1
		for i, attr := range start.Attr {
			if attr.Name.Local != "message-id" {
				continue
			}
			if attr.Name.Space == "" {
				id = i
			} else if id >= 0 {
				start.Attr[id], start.Attr[i] = start.Attr[i], start.Attr[id]
				id = i
			}
		}
	}
	return dec.DecodeElement(v, start)
}

// RawXML is a helper type for getting innerxml content as a byte slice.
type RawXML []byte

func (x *RawXML) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	var inner struct {
		Data []byte `xml:",innerxml"`
	}

	if err := d.DecodeElement(&inner, &start); err != nil {
		return err
	}

	*x = inner.Data
	return nil
}

func (x RawXML) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	inner := struct {
		Data []byte `xml:",innerxml"`
	}{
		Data: []byte(x),
	}
	return e.EncodeElement(&inner, start)
}

// Deprecated: Use [Empty] instead.
//
//go:fix inline
type ExtantBool = Empty

// Deprecated: Use [OKReply] instead.
//
//go:fix inline
type OkReply = OKReply
