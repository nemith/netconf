package nmda

import (
	"encoding/xml"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"nemith.io/netconf"
)

// Filter selects content with either [SubtreeFilter] or [XPathFilter].
type Filter interface {
	xml.Marshaler
	filter()
}

type subtreeFilter struct{ value any }

func (subtreeFilter) filter() {}

// SubtreeFilter selects a subtree. Strings and byte slices contain trusted
// XML. For structs, the fields describe the children of <subtree-filter>.
func SubtreeFilter(value any) Filter { return subtreeFilter{value} }

func (f subtreeFilter) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	start.Name = xml.Name{Local: "subtree-filter"}
	return encodeContent(e, start, f.value)
}

// Both subtree-filter and config are YANG anydata nodes.
func encodeContent(e *xml.Encoder, start xml.StartElement, value any) error {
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
			return fmt.Errorf("nmda: expected XML or a struct for %s, got %T", start.Name.Local, value)
		}
	}
	return e.EncodeElement(value, start)
}

type xpathFilter struct {
	path       string
	namespaces map[string]string
}

func (xpathFilter) filter() {}

// XPathFilter selects nodes with an XPath expression. namespaces maps the
// prefixes used in the expression to namespace URIs.
func XPathFilter(path string, namespaces map[string]string) Filter {
	return xpathFilter{path, namespaces}
}

// Prefixes become part of attribute names, which encoding/xml writes verbatim.
var prefixName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_.-]*$`)

func validBinding(prefix, uri string) bool {
	// Namespaces in XML allows an explicit declaration of the predefined
	// xml binding. Neither reserved namespace can have another prefix.
	switch uri {
	case "http://www.w3.org/XML/1998/namespace":
		return prefix == "xml"
	case "", "http://www.w3.org/2000/xmlns/":
		return false
	default:
		return prefixName.MatchString(prefix) && !strings.HasPrefix(strings.ToLower(prefix), "xml")
	}
}

func (f xpathFilter) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	if strings.TrimSpace(f.path) == "" {
		return fmt.Errorf("get-data: empty XPath filter")
	}
	start.Name = xml.Name{Local: "xpath-filter"}
	for _, prefix := range slices.Sorted(maps.Keys(f.namespaces)) {
		uri := f.namespaces[prefix]
		if !validBinding(prefix, uri) {
			return fmt.Errorf("get-data: invalid namespace binding for prefix %q", prefix)
		}
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: "xmlns:" + prefix}, Value: uri})
	}
	return e.EncodeElement(f.path, start)
}
