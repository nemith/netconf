package data

import (
	"encoding/xml"
	"fmt"
	"reflect"

	"nemith.io/netconf"
)

// Both subtree-filter and config are YANG anydata nodes.
func Encode(e *xml.Encoder, start xml.StartElement, value any) error {
	switch v := value.(type) {
	case string:
		value = netconf.RawXML(v)
	case []byte:
		value = netconf.RawXML(v)
	case netconf.RawXML:
		// Already encodes the children of the supplied element.
	default:
		// encoding/xml silently drops nil pointers and repeats the element
		// for slices. In particular, a dropped filter selects the entire tree.
		rv := reflect.ValueOf(value)
		for rv.Kind() == reflect.Pointer {
			rv = rv.Elem()
		}
		if rv.Kind() != reflect.Struct {
			return fmt.Errorf("expected XML or a struct for %s, got %T", start.Name.Local, value)
		}
	}
	return e.EncodeElement(value, start)
}
