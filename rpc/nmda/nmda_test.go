package nmda

import (
	"context"
	"encoding/xml"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/carlmjohnson/be"
	"nemith.io/netconf"
	"nemith.io/netconf/rpc"
	"nemith.io/netconf/testutil"
)

const (
	namespace   = "urn:ietf:params:xml:ns:yang:ietf-netconf-nmda"
	ds          = `<datastore xmlns:ds="urn:ietf:params:xml:ns:yang:ietf-datastores">ds:`
	origin      = `xmlns:or="urn:ietf:params:xml:ns:yang:ietf-origin"`
	get         = `<get-data xmlns="` + namespace + `">`
	edit        = `<edit-data xmlns="` + namespace + `">`
	operational = ds + `operational</datastore>`
	running     = ds + `running</datastore>`
	users       = `<users xmlns="urn:example:users"/>`
)

func checkXML(t *testing.T, op any, want string) {
	t.Helper()
	got, err := xml.Marshal(op)
	be.NilErr(t, err)
	be.Equal(t, want, string(got))

	// A wrapped operation must retain its own element name and namespace.
	got, err = xml.Marshal(netconf.NewRPC(op))
	be.NilErr(t, err)
	be.Equal(t, `<rpc xmlns="urn:ietf:params:xml:ns:netconf:base:1.0" message-id="">`+want+"</rpc>", string(got))
}

func TestGetDataXML(t *testing.T) {
	checkXML(t, GetData{
		Datastore: Running,
		Filter:    rpc.XPathFilter(`/users/user[@xml:lang="en"]`, map[string]string{"xml": "http://www.w3.org/XML/1998/namespace"}),
	}, get+running+`<xpath-filter xmlns:xml="http://www.w3.org/XML/1998/namespace">/users/user[@xml:lang=&#34;en&#34;]</xpath-filter></get-data>`)
	checkXML(t, GetData{Datastore: Intended}, get+ds+"intended</datastore></get-data>")
	checkXML(t, GetData{Datastore: Running, Filter: rpc.SubtreeFilter(netconf.RawXML(users))},
		get+running+"<subtree-filter>"+users+"</subtree-filter></get-data>")
	checkXML(t, GetData{
		Datastore:    Operational,
		Filter:       rpc.XPathFilter("/u:users/u:user[s:id < 10]", map[string]string{"u": "urn:users", "s": "urn:system"}),
		ConfigFilter: new(false),
		MaxDepth:     1,
	}, get+operational+`<xpath-filter xmlns:s="urn:system" xmlns:u="urn:users">/u:users/u:user[s:id &lt; 10]</xpath-filter>`+
		"<config-filter>false</config-filter><max-depth>1</max-depth></get-data>")
	checkXML(t, GetData{
		Datastore:    Operational,
		ConfigFilter: new(true),
		OriginFilter: []Origin{OriginIntended, OriginSystem},
		MaxDepth:     65535,
		WithOrigin:   true,
		WithDefaults: rpc.DefaultsReportAll,
	}, get+operational+"<config-filter>true</config-filter>"+
		"<origin-filter "+origin+">or:intended</origin-filter>"+
		"<origin-filter "+origin+">or:system</origin-filter>"+
		"<max-depth>65535</max-depth><with-origin></with-origin>"+
		"<with-defaults>report-all</with-defaults></get-data>")
	checkXML(t, GetData{Datastore: Operational, NegatedOriginFilter: []Origin{OriginDefault}},
		get+operational+"<negated-origin-filter "+origin+">or:default</negated-origin-filter></get-data>")
}

func TestEditDataXML(t *testing.T) {
	checkXML(t, EditData{Datastore: Running, Config: netconf.RawXML(users), DefaultOperation: rpc.MergeConfig},
		edit+running+"<default-operation>merge</default-operation><config>"+users+"</config></edit-data>")
	checkXML(t, EditData{Datastore: Candidate, DefaultOperation: rpc.ReplaceConfig,
		Config: rpc.URL("https://example.com/config?a=1&b=2")},
		edit+ds+"candidate</datastore><default-operation>replace</default-operation>"+
			"<url>https://example.com/config?a=1&amp;b=2</url></edit-data>")
	config := struct {
		Name string `xml:"user>name"`
	}{"a & b"}
	checkXML(t, EditData{Datastore: Startup, Config: config},
		edit+ds+"startup</datastore><config><user><name>a &amp; b</name></user></config></edit-data>")
	checkXML(t, GetData{Datastore: Running, Filter: rpc.SubtreeFilter(config)},
		get+running+"<subtree-filter><user><name>a &amp; b</name></user></subtree-filter></get-data>")
}

func TestInvalidOperations(t *testing.T) {
	for _, op := range []any{
		GetData{},
		GetData{Datastore: "ds:running"},
		GetData{Datastore: Running, WithDefaults: "bad"},
		GetData{Datastore: Running, WithOrigin: true},
		GetData{Datastore: Intended, OriginFilter: []Origin{OriginSystem}},
		GetData{Datastore: Operational, OriginFilter: []Origin{OriginSystem}, NegatedOriginFilter: []Origin{OriginUnknown}},
		GetData{Datastore: Operational, OriginFilter: []Origin{""}},
		GetData{Datastore: Running, Filter: rpc.SubtreeFilter(nil)},
		GetData{Datastore: Running, Filter: rpc.SubtreeFilter((*struct{})(nil))},
		GetData{Datastore: Running, Filter: rpc.SubtreeFilter([]string{"a", "b"})},
		GetData{Datastore: Running, Filter: rpc.XPathFilter("", nil)},
		GetData{Datastore: Running, Filter: rpc.XPathFilter("/u:users", map[string]string{"bad prefix": "uri"})},
		GetData{Datastore: Running, Filter: rpc.XPathFilter("/u:users", map[string]string{"xmlns": "uri"})},
		GetData{Datastore: Running, Filter: rpc.XPathFilter("/users", map[string]string{"xml": "urn:wrong"})},
		GetData{Datastore: Running, Filter: rpc.XPathFilter("/users", map[string]string{"XML": "http://www.w3.org/XML/1998/namespace"})},
		GetData{Datastore: Running, Filter: rpc.XPathFilter("/users", map[string]string{"u": "http://www.w3.org/XML/1998/namespace"})},
		GetData{Datastore: Running, Filter: rpc.XPathFilter("/users", map[string]string{"u": "http://www.w3.org/2000/xmlns/"})},
		EditData{Config: netconf.RawXML(users)},
		EditData{Datastore: Running, Config: users},
		GetData{Datastore: Running, Filter: rpc.SubtreeFilter([]byte(users))},
		EditData{Datastore: Operational, Config: netconf.RawXML(users)},
		EditData{Datastore: Intended, Config: netconf.RawXML(users)},
		EditData{Datastore: Running},
		EditData{Datastore: Running, Config: (*struct{})(nil)},
		EditData{Datastore: Running, Config: rpc.URL("")},
		EditData{Datastore: Running, Config: netconf.RawXML(users), DefaultOperation: "bad"},
	} {
		if b, err := xml.Marshal(netconf.NewRPC(op)); err == nil {
			t.Errorf("unexpectedly encoded %#v as %s", op, b)
		}
	}
}

func TestCall(t *testing.T) {
	const data = `<user ` + origin + ` or:origin="or:learned" xmlns="urn:example:users">alice</user>` + users
	const rpcErr = `<rpc-error><error-type>application</error-type><error-tag>operation-failed</error-tag><error-severity>error</error-severity></rpc-error>`
	replies := []string{
		`<data xmlns="` + namespace + `">` + data + "</data>",
		`<data xmlns="` + namespace + `"/>`,
		"<ok/>", rpcErr,
		"<ok/>", "<data/>", rpcErr,
	}
	tr := testutil.NewTransport(func(req string) []string {
		if strings.Contains(req, "<hello") {
			return []string{`<hello xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><capabilities><capability>urn:ietf:params:netconf:base:1.0</capability></capabilities><session-id>1</session-id></hello>`}
		}
		id := testutil.ExtractMessageID(req)
		if strings.Contains(req, "<close-session") {
			return []string{testutil.OKReply(id)}
		}
		body := replies[0]
		replies = replies[1:]
		return []string{testutil.Reply(id, body)}
	})
	s, err := netconf.NewSession(tr)
	be.NilErr(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	defer func() { be.NilErr(t, s.Close(ctx)) }()

	read := GetData{Datastore: Operational, WithOrigin: true}
	got, err := read.Call(ctx, s)
	be.NilErr(t, err)
	be.Equal(t, data, string(got))
	got, err = read.Call(ctx, s)
	be.NilErr(t, err)
	be.Zero(t, len(got))
	_, err = read.Call(ctx, s)
	be.Nonzero(t, err)
	be.In(t, "<data> not received", err.Error())
	_, err = read.Call(ctx, s)
	var rpcErrors netconf.RPCErrors
	be.True(t, errors.As(err, &rpcErrors))

	write := EditData{Datastore: Candidate, Config: netconf.RawXML(users)}
	be.NilErr(t, write.Call(ctx, s))
	err = write.Call(ctx, s)
	be.Nonzero(t, err)
	be.In(t, "<ok> not received", err.Error())
	be.True(t, errors.As(write.Call(ctx, s), &rpcErrors))
	be.In(t, get+operational, tr.Outputs()[1])
	be.In(t, edit+ds+"candidate</datastore>", tr.Outputs()[5])
}
