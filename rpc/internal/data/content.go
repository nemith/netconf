package data

import (
	"encoding/xml"
	"fmt"
	"reflect"
)

// Content encodes the children of one config or subtree filter element.
type Content struct{ Value any }

func (c Content) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return Encode(e, start, c.Value)
}

// Encode rejects ambiguous strings and slices. A nil pointer would
// silently omit the filter and potentially select the entire datastore.
func Encode(e *xml.Encoder, start xml.StartElement, value any) error {
	v := reflect.ValueOf(value)
	for v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if !v.IsValid() {
		return fmt.Errorf("missing content for <%s>", start.Name.Local)
	}
	if _, ok := value.(xml.Marshaler); !ok && v.Kind() != reflect.Struct {
		return fmt.Errorf("invalid content %T for <%s>: use netconf.RawXML for trusted XML or a struct", value, start.Name.Local)
	}
	return e.EncodeElement(value, start)
}
