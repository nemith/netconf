// Package nmda implements the NETCONF get-data and edit-data operations
// defined by [RFC 8526]. The server must support the ietf-netconf-nmda module.
//
// [RFC 8526]: https://www.rfc-editor.org/rfc/rfc8526.html
package nmda

import (
	"encoding/xml"
	"fmt"
)

// Datastore identifies a standard ietf-datastores datastore (RFC 8342).
type Datastore string

const (
	Running     Datastore = "running"
	Candidate   Datastore = "candidate"
	Startup     Datastore = "startup"
	Intended    Datastore = "intended"
	Operational Datastore = "operational"
)

func (d Datastore) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	switch d {
	case Running, Candidate, Startup, Intended, Operational:
	default:
		return fmt.Errorf("nmda: invalid datastore %q", d)
	}
	return encodeIdentity(e, start, "ds", "urn:ietf:params:xml:ns:yang:ietf-datastores", string(d))
}

// Origin describes where a configuration value in operational data came from.
type Origin string

const (
	OriginIntended Origin = "intended"
	OriginDynamic  Origin = "dynamic"
	OriginSystem   Origin = "system"
	OriginLearned  Origin = "learned"
	OriginDefault  Origin = "default"
	OriginUnknown  Origin = "unknown"
)

func (o Origin) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	switch o {
	case OriginIntended, OriginDynamic, OriginSystem, OriginLearned, OriginDefault, OriginUnknown:
	default:
		return fmt.Errorf("nmda: invalid origin %q", o)
	}
	return encodeIdentity(e, start, "or", "urn:ietf:params:xml:ns:yang:ietf-origin", string(o))
}

// An identityref is a qualified name in the element's text. encoding/xml
// cannot infer the corresponding prefix declaration from character data.
func encodeIdentity(e *xml.Encoder, start xml.StartElement, prefix, namespace, name string) error {
	start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: "xmlns:" + prefix}, Value: namespace})
	return e.EncodeElement(prefix+":"+name, start)
}
