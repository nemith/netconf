package rpc

import (
	"encoding/xml"
	"fmt"
	"reflect"
)

// Source selects a Datastore, URL, or inline Config for CopyConfig or Validate.
type Source interface {
	xml.Marshaler
	source()
}

// Target selects a Datastore or URL for CopyConfig.
type Target interface {
	xml.Marshaler
	target()
}

func (Datastore) source() {}
func (Datastore) target() {}
func (URL) source()       {}
func (URL) target()       {}

type configSource struct {
	Value any `xml:"config"`
}

func (configSource) source() {}

// Config wraps the children of <config> for use as an inline source.
// Pass a struct, an XML marshaler, or netconf.RawXML for trusted markup.
func Config(value any) Source { return configSource{value} }

func (c configSource) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	if missing(c.Value) {
		return fmt.Errorf("missing inline configuration")
	}
	type wire configSource
	return e.EncodeElement(wire(c), start)
}

func missing(v any) bool {
	return v == nil || (reflect.ValueOf(v).Kind() == reflect.Pointer && reflect.ValueOf(v).IsNil())
}
