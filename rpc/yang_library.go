package rpc

import (
	"context"
	"encoding/xml"
	"fmt"

	"nemith.io/netconf"
)

// GetYANGLibrary reads the device's module inventory with a filtered get.
// Set Legacy for servers advertising only :yang-library:1.0 (RFC 7895).
type GetYANGLibrary struct{ Legacy bool }

func (op GetYANGLibrary) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	filter := `<yang-library xmlns="urn:ietf:params:xml:ns:yang:ietf-yang-library"/>`
	if op.Legacy {
		filter = `<modules-state xmlns="urn:ietf:params:xml:ns:yang:ietf-yang-library"/>`
	}
	return (Get{Filter: SubtreeFilter(netconf.RawXML(filter))}).MarshalXML(e, start)
}

// YANGLibrary describes the modules available in each datastore (RFC 8525).
type YANGLibrary struct {
	ContentID  string      `xml:"content-id"`
	ModuleSets []ModuleSet `xml:"module-set"`
	Schemas    []struct {
		Name       string   `xml:"name"`
		ModuleSets []string `xml:"module-set"`
	} `xml:"schema"`
	Datastores []struct {
		// Name is the identityref as spelled by the server, including any prefix.
		Name   string `xml:"name"`
		Schema string `xml:"schema"`
	} `xml:"datastore"`
}

// ModuleSet distinguishes implemented modules from imports.
type ModuleSet struct {
	Name    string       `xml:"name"`
	Modules []YANGModule `xml:"module"`
	Imports []YANGModule `xml:"import-only-module"`
}

// YANGModule describes one revision of a module and its enabled features.
type YANGModule struct {
	// AugmentedBy lists modules augmenting this one (RFC 10035).
	AugmentedBy []string        `xml:"urn:ietf:params:xml:ns:yang:ietf-yang-library-augmentedby augmented-by"`
	Name        string          `xml:"name"`
	Revision    string          `xml:"revision"`
	Namespace   string          `xml:"namespace"`
	Locations   []string        `xml:"location"`
	Features    []string        `xml:"feature"`
	Deviations  []string        `xml:"deviation"`
	Submodules  []YANGSubmodule `xml:"submodule"`
}

// YANGSubmodule is a submodule included by its enclosing module.
type YANGSubmodule struct {
	Name      string   `xml:"name"`
	Revision  string   `xml:"revision"`
	Locations []string `xml:"location"`
}

// Call returns the module inventory. Legacy replies use module-set-id as
// ContentID and a single unnamed module set without datastore mappings.
func (op GetYANGLibrary) Call(ctx context.Context, caller netconf.Caller) (*YANGLibrary, error) {
	var reply struct {
		Data struct {
			Library *YANGLibrary `xml:"urn:ietf:params:xml:ns:yang:ietf-yang-library yang-library"`
			Legacy  *struct {
				ID      string `xml:"module-set-id"`
				Modules []struct {
					YANGModule
					Conformance string `xml:"conformance-type"`
					Schema      string `xml:"schema"`
					Deviations  []struct {
						Name string `xml:"name"`
					} `xml:"deviation"`
					Submodules []struct {
						YANGSubmodule
						Schema string `xml:"schema"`
					} `xml:"submodule"`
				} `xml:"module"`
			} `xml:"urn:ietf:params:xml:ns:yang:ietf-yang-library modules-state"`
		} `xml:"data"`
	}
	if err := caller.Call(ctx, op, &reply); err != nil {
		return nil, err
	}
	if !op.Legacy {
		if reply.Data.Library == nil {
			return nil, fmt.Errorf("get: <yang-library> not received")
		}
		return reply.Data.Library, nil
	}
	legacy := reply.Data.Legacy
	if legacy == nil {
		return nil, fmt.Errorf("get: <modules-state> not received")
	}
	var set ModuleSet
	for _, entry := range legacy.Modules {
		m := entry.YANGModule
		if entry.Schema != "" {
			m.Locations = []string{entry.Schema}
		}
		for _, dev := range entry.Deviations {
			m.Deviations = append(m.Deviations, dev.Name)
		}
		for _, sub := range entry.Submodules {
			if sub.Schema != "" {
				sub.Locations = []string{sub.Schema}
			}
			m.Submodules = append(m.Submodules, sub.YANGSubmodule)
		}
		if entry.Conformance == "import" {
			set.Imports = append(set.Imports, m)
		} else {
			set.Modules = append(set.Modules, m)
		}
	}
	return &YANGLibrary{ContentID: legacy.ID, ModuleSets: []ModuleSet{set}}, nil
}
