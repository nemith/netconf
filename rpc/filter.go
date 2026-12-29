package rpc

import (
	"encoding/xml"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"nemith.io/netconf/rpc/internal/data"
)

const nmdaNamespace = "urn:ietf:params:xml:ns:yang:ietf-netconf-nmda"

// Filter selects a subtree or XPath expression for base NETCONF and NMDA operations.
type Filter interface {
	xml.Marshaler
	filter()
}

type subtreeFilter struct{ value any }

func (subtreeFilter) filter() {}

// SubtreeFilter selects a subtree. Strings and byte slices contain trusted
// XML. For structs, the fields describe the children of the filter element.
func SubtreeFilter(value any) Filter { return subtreeFilter{value} }

func (f subtreeFilter) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	if start.Name.Space == nmdaNamespace {
		start.Name = xml.Name{Local: "subtree-filter"}
	} else {
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: "type"}, Value: "subtree"})
	}
	return data.Encode(e, start, f.value)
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
		return fmt.Errorf("empty XPath filter")
	}
	var text string
	if start.Name.Space == nmdaNamespace {
		start.Name = xml.Name{Local: "xpath-filter"}
		text = f.path
	} else {
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: "type"}, Value: "xpath"}, xml.Attr{Name: xml.Name{Local: "select"}, Value: f.path})
	}
	for _, prefix := range slices.Sorted(maps.Keys(f.namespaces)) {
		uri := f.namespaces[prefix]
		if !validBinding(prefix, uri) {
			return fmt.Errorf("invalid namespace binding for prefix %q", prefix)
		}
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: "xmlns:" + prefix}, Value: uri})
	}
	return e.EncodeElement(text, start)
}
