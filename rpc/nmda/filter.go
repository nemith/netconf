package nmda

import "nemith.io/netconf/rpc"

// Deprecated: Use [rpc.Filter] instead.
//
//go:fix inline
type Filter = rpc.Filter

// Deprecated: Use [rpc.SubtreeFilter] instead.
//
//go:fix inline
func SubtreeFilter(value any) rpc.Filter { return rpc.SubtreeFilter(value) }

// Deprecated: Use [rpc.XPathFilter] instead.
//
//go:fix inline
func XPathFilter(path string, namespaces map[string]string) rpc.Filter {
	return rpc.XPathFilter(path, namespaces)
}
