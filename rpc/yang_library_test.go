package rpc

import (
	"testing"

	"github.com/carlmjohnson/be"
)

func TestGetYANGLibrary(t *testing.T) {
	const ns = ` xmlns="urn:ietf:params:xml:ns:yang:ietf-yang-library"`
	const module = `<module><name>example</name><feature>test</feature>
 <augmented-by xmlns="urn:ietf:params:xml:ns:yang:ietf-yang-library-augmentedby">augment</augmented-by>
 <augmented-by xmlns="urn:other">ignore</augmented-by>`
	for _, legacy := range []bool{false, true} {
		op := GetYANGLibrary{Legacy: legacy}
		root := "yang-library"
		body := `<content-id>1</content-id><module-set><name>common</name>` + module +
			`<location>url</location><deviation>dev</deviation><submodule><name>sub</name><location>x</location></submodule></module>
 <import-only-module><name>other</name></import-only-module></module-set>
 <schema><name>cfg</name><module-set>common</module-set></schema>
 <datastore><name xmlns:ds="urn:ietf:params:xml:ns:yang:ietf-datastores">ds:running</name><schema>cfg</schema></datastore>`
		if legacy {
			root = "modules-state"
			body = `<module-set-id>1</module-set-id>` + module +
				`<schema>url</schema><deviation><name>dev</name></deviation><submodule><name>sub</name><schema>x</schema></submodule>
 <conformance-type>implement</conformance-type></module><module><name>other</name><conformance-type>import</conformance-type></module>`
		}
		checkOperationXML(t, op, `<get xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><filter type="subtree"><`+root+ns+`/></filter></get>`)
		s, tr := mockSession(t, "<data><"+root+ns+">"+body+"</"+root+"></data>")
		lib, err := op.Call(t.Context(), s)
		be.NilErr(t, err)
		checkRequest(t, tr, op)
		be.Equal(t, "1", lib.ContentID)
		if !legacy {
			be.Equal(t, "cfg", lib.Datastores[0].Schema)
			be.Equal(t, lib.ModuleSets[0].Name, lib.Schemas[0].ModuleSets[0])
		}
		set := lib.ModuleSets[0]
		be.Equal(t, "other", set.Imports[0].Name)
		be.DeepEqual(t, YANGModule{Name: "example", AugmentedBy: []string{"augment"}, Features: []string{"test"}, Deviations: []string{"dev"}, Locations: []string{"url"}, Submodules: []YANGSubmodule{{Name: "sub", Locations: []string{"x"}}}}, set.Modules[0])
		s, _ = mockSession(t, "<data/>")
		_, err = op.Call(t.Context(), s)
		be.Nonzero(t, err)
		s, _ = mockSession(t, rpcErrorReply)
		_, err = op.Call(t.Context(), s)
		checkRPCError(t, err)
	}
}
