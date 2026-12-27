package nmda_test

import (
	"context"
	"encoding/xml"
	"fmt"
	"log"

	"nemith.io/netconf"
	"nemith.io/netconf/rpc"
	"nemith.io/netconf/rpc/nmda"
)

func ExampleGetData() {
	var s *netconf.Session // An established session with XPath and origin support.

	op := nmda.GetData{
		Datastore: nmda.Operational,
		Filter: nmda.XPathFilter("/if:interfaces/if:interface", map[string]string{
			"if": "urn:ietf:params:xml:ns:yang:ietf-interfaces",
		}),
		ConfigFilter: new(true),
		WithOrigin:   true,
	}
	data, err := op.Call(context.Background(), s)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s\n", data)
}

func ExampleEditData() {
	// Use struct fields to escape values, then inspect the operation before
	// sending it with op.Call(ctx, session).
	config := struct {
		System struct {
			Hostname string `xml:"hostname"`
		} `xml:"urn:ietf:params:xml:ns:yang:ietf-system system"`
	}{}
	config.System.Hostname = "edge-01"
	op := nmda.EditData{
		Datastore:        nmda.Candidate,
		DefaultOperation: rpc.MergeConfig,
		Config:           config,
	}
	data, err := xml.MarshalIndent(op, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(data))
	// Output:
	// <edit-data xmlns="urn:ietf:params:xml:ns:yang:ietf-netconf-nmda">
	//   <datastore xmlns:ds="urn:ietf:params:xml:ns:yang:ietf-datastores">ds:candidate</datastore>
	//   <default-operation>merge</default-operation>
	//   <config>
	//     <system xmlns="urn:ietf:params:xml:ns:yang:ietf-system">
	//       <hostname>edge-01</hostname>
	//     </system>
	//   </config>
	// </edit-data>
}
