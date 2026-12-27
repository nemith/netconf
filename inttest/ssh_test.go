//go:build inttest

package inttest

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/carlmjohnson/be"
	"golang.org/x/crypto/ssh"
	"nemith.io/netconf"
	"nemith.io/netconf/pool"
	"nemith.io/netconf/rpc"
	"nemith.io/netconf/transport"
	ncssh "nemith.io/netconf/transport/ssh"
)

var dut struct {
	addr         string
	ssh          *ssh.ClientConfig
	rpcTimeout   time.Duration
	readyTimeout time.Duration
	caps         *netconf.CapabilitySet
}

func envDuration(name string, fallback time.Duration) (time.Duration, error) {
	value := os.Getenv(name)
	if value == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration, got %q", name, value)
	}
	return d, nil
}

func configureDUT() error {
	host, user := os.Getenv("NETCONF_DUT_SSHHOST"), os.Getenv("NETCONF_DUT_SSHUSER")
	if host == "" || user == "" {
		return errors.New("integration tests require NETCONF_DUT_SSHHOST and NETCONF_DUT_SSHUSER")
	}
	port := os.Getenv("NETCONF_DUT_SSHPORT")
	if port == "" {
		port = "830"
	}
	dut.addr = net.JoinHostPort(host, port)
	dut.ssh = &ssh.ClientConfig{User: user, HostKeyCallback: ssh.InsecureIgnoreHostKey()}
	if password := os.Getenv("NETCONF_DUT_SSHPASS"); password != "" {
		dut.ssh.Auth = []ssh.AuthMethod{
			ssh.Password(password),
			ssh.KeyboardInteractive(func(_ string, _ string, questions []string, _ []bool) ([]string, error) {
				answers := make([]string, len(questions))
				for i := range answers {
					answers[i] = password
				}
				return answers, nil
			}),
		}
	} else if path := os.Getenv("NETCONF_DUT_SSHKEYFILE"); path != "" {
		key, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		signer, err := ssh.ParsePrivateKey(key)
		if err != nil {
			return err
		}
		dut.ssh.Auth = []ssh.AuthMethod{ssh.PublicKeys(signer)}
	} else {
		return errors.New("integration tests require NETCONF_DUT_SSHPASS or NETCONF_DUT_SSHKEYFILE")
	}
	var err error
	dut.rpcTimeout, err = envDuration("NETCONF_DUT_RPC_TIMEOUT", 30*time.Second)
	if err != nil {
		return err
	}
	dut.readyTimeout, err = envDuration("NETCONF_DUT_READY_TIMEOUT", 5*time.Minute)
	return err
}

// Keep the raw transport so a deadline can interrupt both hello and cleanup,
// including a peer that stops reading or sends an incomplete reply.
func connect(ctx context.Context, input, output io.Writer, opts ...netconf.SessionOption) (*netconf.Session, *ncssh.Transport, error) {
	tr, err := ncssh.Dial(ctx, "tcp", dut.addr, dut.ssh)
	if err != nil {
		return nil, nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = tr.Close() })
	defer stop()
	tr.DebugCapture(input, output)
	opts = append(opts, netconf.WithHelloTimeout(dut.rpcTimeout))
	session, err := netconf.NewSession(tr, opts...)
	if err != nil {
		return nil, nil, err // NewSession closes the transport on failure.
	}
	return session, tr, nil
}

func closeSession(session *netconf.Session, tr *ncssh.Transport) error {
	ctx, cancel := context.WithTimeout(context.Background(), dut.rpcTimeout)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { _ = tr.Close() })
	defer stop()
	err := session.Close(ctx)
	return errors.Join(err, ctx.Err())
}

func waitForDUT() error {
	ctx, cancel := context.WithTimeout(context.Background(), dut.readyTimeout)
	defer cancel()
	var lastErr error
	for {
		attempt, done := context.WithTimeout(ctx, dut.rpcTimeout)
		session, tr, err := connect(attempt, nil, nil)
		done()
		if err == nil {
			dut.caps = session.ServerCaps()
			if session.SessionID() == 0 || dut.caps.Len() == 0 {
				_ = tr.Close()
				return errors.New("DUT sent an invalid NETCONF hello")
			}
			return closeSession(session, tr)
		}
		lastErr = err
		fmt.Fprintf(os.Stderr, "waiting for NETCONF on %s: %v\n", dut.addr, err)
		select {
		case <-ctx.Done():
			return fmt.Errorf("NETCONF readiness deadline: %w (last attempt: %w)", ctx.Err(), lastErr)
		case <-time.After(2 * time.Second):
		}
	}
}

func TestMain(m *testing.M) {
	if err := configureDUT(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := waitForDUT(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func rpcContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), dut.rpcTimeout)
	t.Cleanup(cancel)
	return ctx
}

func setupSSH(t *testing.T, capability string, opts ...netconf.SessionOption) *netconf.Session {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), dut.rpcTimeout)
	defer cancel()
	var input, output io.Writer
	if os.Getenv("NETCONF_DUT_DEBUG") == "1" {
		input, output = newLogWriter("S:", t), newLogWriter("C:", t)
	}
	opts = append(opts, netconf.WithCapability(capability))
	session, tr, err := connect(ctx, input, output, opts...)
	be.NilErr(t, err)
	t.Cleanup(func() {
		if err := closeSession(session, tr); err != nil {
			t.Errorf("close session: %v", err)
		}
	})
	be.Nonzero(t, session.SessionID())
	be.True(t, session.ServerCaps().Has(capability))
	return session
}

func hasCapability(caps *netconf.CapabilitySet, capability string) bool {
	for value := range caps.All() {
		base, _, _ := strings.Cut(value, "?")
		if base == netconf.ExpandCapability(capability) {
			return true
		}
	}
	return false
}

func checkXML(t *testing.T, data []byte) {
	t.Helper()
	// NETCONF data is an XML fragment, potentially with multiple root elements.
	d := xml.NewDecoder(bytes.NewReader(data))
	for {
		_, err := d.Token()
		if errors.Is(err, io.EOF) {
			return
		}
		be.NilErr(t, err)
	}
}

func forEachVersion(t *testing.T, test func(*testing.T, string)) {
	t.Helper()
	for _, version := range []struct{ name, capability string }{
		{"1.0", netconf.CapNetConf10},
		{"1.1", netconf.CapNetConf11},
	} {
		t.Run(version.name, func(t *testing.T) {
			if !dut.caps.Has(version.capability) {
				t.Skipf("DUT does not advertise NETCONF %s", version.name)
			}
			test(t, version.capability)
		})
	}
}

func TestROHello(t *testing.T) {
	forEachVersion(t, func(t *testing.T, capability string) {
		s := setupSSH(t, capability)
		for capability := range s.ServerCaps().All() {
			t.Log(capability)
		}
	})
}

func TestROPool(t *testing.T) {
	forEachVersion(t, func(t *testing.T, capability string) {
		var opened atomic.Int64
		p := pool.New(func(ctx context.Context) (transport.Transport, error) {
			tr, err := ncssh.Dial(ctx, "tcp", dut.addr, dut.ssh)
			if err != nil {
				return nil, err
			}
			if os.Getenv("NETCONF_DUT_DEBUG") == "1" {
				tr.DebugCapture(newLogWriter("S:", t), newLogWriter("C:", t))
			}
			opened.Add(1)
			return tr, nil
		}, pool.WithSessionOptions(
			netconf.WithCapability(capability),
			netconf.WithHelloTimeout(dut.rpcTimeout),
		))
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), dut.rpcTimeout)
			defer cancel()
			if err := p.Close(ctx); err != nil {
				t.Errorf("close pool: %v", err)
			}
		})

		s, err := p.Acquire(rpcContext(t))
		be.NilErr(t, err)
		sessionID := s.SessionID()
		be.Nonzero(t, sessionID)
		data, err := (rpc.GetConfig{Source: rpc.Running}).Call(rpcContext(t), s)
		be.NilErr(t, err)
		checkXML(t, data)
		be.Equal(t, int64(1), opened.Load())
		s.Release()

		s, err = p.Acquire(rpcContext(t))
		be.NilErr(t, err)
		be.Equal(t, sessionID, s.SessionID())
		data, err = (rpc.GetConfig{Source: rpc.Running}).Call(rpcContext(t), s)
		be.NilErr(t, err)
		checkXML(t, data)
		be.Equal(t, int64(1), opened.Load())
		be.NilErr(t, s.Close(rpcContext(t)))
		be.Equal(t, sessionID, s.SessionID())

		s, err = p.Acquire(rpcContext(t))
		be.NilErr(t, err)
		be.Nonzero(t, s.SessionID())
		data, err = (rpc.GetConfig{Source: rpc.Running}).Call(rpcContext(t), s)
		be.NilErr(t, err)
		checkXML(t, data)
		be.Equal(t, int64(2), opened.Load())
		s.Release()
	})
}

func TestROGetConfig(t *testing.T) {
	forEachVersion(t, func(t *testing.T, capability string) {
		s := setupSSH(t, capability)
		for _, store := range []rpc.Datastore{rpc.Running, rpc.Candidate, rpc.Startup} {
			t.Run(string(store), func(t *testing.T) {
				if store != rpc.Running && !hasCapability(s.ServerCaps(), ":"+string(store)+":1.0") {
					t.Skipf("DUT does not advertise %s", store)
				}
				config, err := (rpc.GetConfig{Source: store}).Call(rpcContext(t), s)
				be.NilErr(t, err)
				checkXML(t, config)
			})
		}
	})
}

func TestROGetEmptySubtree(t *testing.T) {
	forEachVersion(t, func(t *testing.T, capability string) {
		s := setupSSH(t, capability)
		// RFC 6241 section 6.4.2: an empty subtree filter selects nothing.
		filter := rpc.SubtreeFilter("")
		get := rpc.Get{Filter: filter}.Call
		if os.Getenv("NETCONF_DUT_FLAVOR") == "cjunosevolved" {
			// Junos Evolved returns database-status-information for an empty <get>.
			get = rpc.GetConfig{Source: rpc.Running, Filter: filter}.Call
		}
		data, err := get(rpcContext(t), s)
		be.NilErr(t, err)
		be.Equal(t, "", strings.TrimSpace(string(data)))
	})
}

func TestROValidate(t *testing.T) {
	forEachVersion(t, func(t *testing.T, capability string) {
		if !hasCapability(dut.caps, ":validate:1.0") && !hasCapability(dut.caps, ":validate:1.1") {
			t.Skip("DUT does not advertise validate")
		}
		s := setupSSH(t, capability)
		source := rpc.Running
		if os.Getenv("NETCONF_DUT_FLAVOR") == "cjunosevolved" {
			// Junos Evolved rejects <running/> as a validation source.
			source = rpc.Candidate
		}
		be.NilErr(t, rpc.Validate{Source: source}.Call(rpcContext(t), s))
	})
}

func TestROXPath(t *testing.T) {
	forEachVersion(t, func(t *testing.T, capability string) {
		s := setupSSH(t, capability)
		if !hasCapability(s.ServerCaps(), ":xpath:1.0") {
			t.Skip("DUT does not advertise XPath")
		}
		op := rpc.GetConfig{Source: rpc.Running, Filter: rpc.XPathFilter("/*[false()]", nil)}
		data, err := op.Call(rpcContext(t), s)
		be.NilErr(t, err)
		be.Equal(t, "", strings.TrimSpace(string(data)))
	})
}

func TestROWithDefaults(t *testing.T) {
	forEachVersion(t, func(t *testing.T, capability string) {
		s := setupSSH(t, capability)
		for capability := range s.ServerCaps().All() {
			base, query, _ := strings.Cut(capability, "?")
			if base != netconf.ExpandCapability(":with-defaults:1.0") {
				continue
			}
			params, err := url.ParseQuery(query)
			be.NilErr(t, err)
			mode := params.Get("basic-mode")
			be.Nonzero(t, mode)
			op := rpc.GetConfig{Source: rpc.Running, WithDefaults: rpc.WithDefaultsMode(mode)}
			data, err := op.Call(rpcContext(t), s)
			be.NilErr(t, err)
			checkXML(t, data)
			return
		}
		t.Skip("DUT does not advertise with-defaults")
	})
}

func TestRORPCError(t *testing.T) {
	forEachVersion(t, func(t *testing.T, capability string) {
		s := setupSSH(t, capability)
		data, err := (rpc.GetConfig{Source: "non-exist"}).Call(rpcContext(t), s)
		be.Zero(t, data)
		var rpcErr netconf.RPCError
		be.True(t, errors.As(err, &rpcErr))
		be.Nonzero(t, rpcErr.Tag)
		// An RPC error must not poison the next request on the session.
		_, err = (rpc.GetConfig{Source: rpc.Running}).Call(rpcContext(t), s)
		be.NilErr(t, err)
	})
}

func TestROConcurrentRPCs(t *testing.T) {
	forEachVersion(t, func(t *testing.T, capability string) {
		s := setupSSH(t, capability)
		ctx := rpcContext(t)
		var wg sync.WaitGroup
		results := make(chan error, 8)
		for i := range 8 {
			wg.Go(func() {
				// Mix success and error replies to exercise message-id routing.
				source := rpc.Running
				if i%2 == 1 {
					source = "non-exist"
				}
				_, err := (rpc.GetConfig{Source: source}).Call(ctx, s)
				if i%2 == 1 {
					var rpcErr netconf.RPCError
					if err == nil {
						err = fmt.Errorf("request %d: expected RPC error, got success", i)
					} else if !errors.As(err, &rpcErr) {
						err = fmt.Errorf("request %d: expected RPC error, got %w", i, err)
					} else {
						err = nil
					}
				}
				results <- err
			})
		}
		wg.Wait()
		close(results)
		for err := range results {
			be.NilErr(t, err)
		}
	})
}

func TestROJunosCommand(t *testing.T) {
	flavor := os.Getenv("NETCONF_DUT_FLAVOR")
	if flavor != "junos" && flavor != "cjunosevolved" {
		t.Skip("Junos only")
	}
	if flavor == "cjunosevolved" && !dut.caps.Has(netconf.CapNetConf11) {
		t.Fatal("cJunos did not advertise NETCONF 1.1 with RFC 6242 enabled")
	}
	forEachVersion(t, func(t *testing.T, capability string) {
		s := setupSSH(t, capability)
		cmd := struct {
			XMLName xml.Name `xml:"command"`
			Command string   `xml:",chardata"`
		}{Command: "show version"}
		var reply struct {
			netconf.RPCReply
			Output string `xml:",innerxml"`
		}
		be.NilErr(t, s.Call(rpcContext(t), &cmd, &reply))
		be.Nonzero(t, reply.Output)
	})
}

func TestRWCreateSubscription(t *testing.T) {
	forEachVersion(t, func(t *testing.T, capability string) {
		if !hasCapability(dut.caps, ":notification:1.0") {
			t.Skip("DUT does not advertise notifications")
		}
		started := make(chan uint64, 1)
		s := setupSSH(t, capability, netconf.WithNotifHandlerFunc(func(_ context.Context, msg *netconf.Message) {
			var event struct {
				ID uint64 `xml:"netconf-session-start>session-id"`
			}
			if err := msg.Decode(&event); err != nil {
				t.Errorf("decode notification: %v", err)
			} else if event.ID != 0 {
				select {
				case started <- event.ID:
				default:
				}
			}
		}))
		if os.Getenv("NETCONF_DUT_FLAVOR") != "netopeer2" {
			be.NilErr(t, rpc.CreateSubscription{}.Call(rpcContext(t), s))
			return
		}
		// Subscribe only to session starts so cleanup cannot trigger a second
		// notification while the subscription session is closing.
		filter := rpc.SubtreeFilter(`<netconf-session-start xmlns="urn:ietf:params:xml:ns:yang:ietf-netconf-notifications"/>`)
		be.NilErr(t, rpc.CreateSubscription{Filter: filter}.Call(rpcContext(t), s))
		other := setupSSH(t, capability)
		ctx := rpcContext(t)
		select {
		case id := <-started:
			be.Equal(t, other.SessionID(), id)
		case <-ctx.Done():
			t.Fatalf("waiting for netconf-session-start: %v", ctx.Err())
		}
	})
}

func TestRWKillSession(t *testing.T) {
	forEachVersion(t, func(t *testing.T, capability string) {
		s := setupSSH(t, capability)
		// The target should be disconnected by the server, so it cannot use
		// setupSSH's cleanup which expects a successful close-session exchange.
		target, tr, err := connect(rpcContext(t), nil, nil, netconf.WithCapability(capability), netconf.WithLogger(nil))
		be.NilErr(t, err)
		t.Cleanup(func() {
			select {
			case <-target.Done():
			default:
				_ = closeSession(target, tr)
			}
		})
		id := target.SessionID()
		if id == 0 || id == s.SessionID() || uint64(uint(id)) != id {
			t.Fatalf("invalid target session ID %d (caller %d)", id, s.SessionID())
		}
		be.NilErr(t, rpc.KillSession{SessionID: uint(id)}.Call(rpcContext(t), s))
		ctx := rpcContext(t)
		// cEOS leaves the SSH channel idle until the next request. Verify that
		// the target no longer serves RPCs and still require session shutdown.
		if os.Getenv("NETCONF_DUT_FLAVOR") == "eos" {
			_, err := (rpc.Get{Filter: rpc.SubtreeFilter("")}).Call(ctx, target)
			if !errors.Is(err, netconf.ErrClosed) {
				t.Fatalf("expected session %d to be closed after kill-session, got %v", id, err)
			}
		}
		select {
		case <-target.Done():
		case <-ctx.Done():
			t.Fatalf("session %d still open after kill-session: %v", id, ctx.Err())
		}
		// The caller must still be usable.
		_, err = (rpc.GetConfig{Source: rpc.Running}).Call(rpcContext(t), s)
		be.NilErr(t, err)
	})
}

func TestRWLockUnlock(t *testing.T) {
	forEachVersion(t, func(t *testing.T, capability string) {
		if !hasCapability(dut.caps, ":candidate:1.0") {
			t.Skip("DUT does not advertise candidate")
		}
		s := setupSSH(t, capability)
		be.NilErr(t, rpc.Lock{Target: rpc.Candidate}.Call(rpcContext(t), s))
		be.NilErr(t, rpc.Unlock{Target: rpc.Candidate}.Call(rpcContext(t), s))
	})
}

func TestRWPartialLock(t *testing.T) {
	forEachVersion(t, func(t *testing.T, capability string) {
		if !hasCapability(dut.caps, ":partial-lock:1.0") || !hasCapability(dut.caps, ":xpath:1.0") {
			t.Skip("requires partial-lock and XPath")
		}
		s := setupSSH(t, capability)
		lock, err := (rpc.PartialLock{Select: []string{"/*"}}).Call(rpcContext(t), s)
		be.NilErr(t, err)
		be.Nonzero(t, lock.LockID)
		be.NilErr(t, rpc.PartialUnlock{LockID: lock.LockID}.Call(rpcContext(t), s))
	})
}

// Each fixture changes one leaf outside the NETCONF connection settings.
type configFixture struct {
	session *netconf.Session
	leaf    xml.Name
	wrap    string
	before  *string
	after   *string
}

func setupCandidate(t *testing.T, capability string) *configFixture {
	t.Helper()
	if !hasCapability(dut.caps, ":candidate:1.0") {
		t.Skip("DUT does not advertise candidate")
	}
	f := &configFixture{after: new("netconf-test")}
	switch flavor := os.Getenv("NETCONF_DUT_FLAVOR"); flavor {
	case "netopeer2":
		f.leaf = xml.Name{Space: "urn:nemith:netconf:test", Local: "marker"}
		f.wrap = "%s"
	case "srlinux":
		f.leaf = xml.Name{Space: "urn:nokia.com:srlinux:linux:system-info", Local: "location"}
		f.wrap = `<system xmlns="urn:nokia.com:srlinux:general:system"><information xmlns="urn:nokia.com:srlinux:linux:system-info">%s</information></system>`
	case "eos":
		f.leaf = xml.Name{Space: "http://openconfig.net/yang/system", Local: "hostname"}
		f.wrap = `<system xmlns="http://openconfig.net/yang/system"><config>%s</config></system>`
	default:
		t.Skipf("no datastore fixture for %q", flavor)
	}
	f.session = setupSSH(t, capability)
	be.NilErr(t, rpc.Lock{Target: rpc.Candidate}.Call(rpcContext(t), f.session))
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), dut.rpcTimeout)
		defer cancel()
		be.NilErr(t, rpc.Unlock{Target: rpc.Candidate}.Call(ctx, f.session))
	})
	f.before = f.read(t, rpc.Running)
	if f.before != nil && *f.before == *f.after {
		f.after = new("netconf-test-alt")
	}
	return f
}

func (f *configFixture) xml(t *testing.T, value *string) string {
	t.Helper()
	leaf := struct {
		XMLName   xml.Name
		Operation string `xml:"urn:ietf:params:xml:ns:netconf:base:1.0 operation,attr,omitempty"`
		Value     string `xml:",chardata"`
	}{XMLName: f.leaf}
	if value == nil {
		leaf.Operation = "remove"
	} else {
		leaf.Value = *value
	}
	data, err := xml.Marshal(leaf)
	be.NilErr(t, err)
	return fmt.Sprintf(f.wrap, data)
}

// A missing leaf and an explicitly configured empty string need different cleanup.
func (f *configFixture) read(t *testing.T, source rpc.Datastore) *string {
	t.Helper()
	filter := rpc.SubtreeFilter(f.xml(t, new("")))
	data, err := (rpc.GetConfig{Source: source, Filter: filter}).Call(rpcContext(t), f.session)
	be.NilErr(t, err)
	d := xml.NewDecoder(bytes.NewReader(data))
	for {
		token, err := d.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		be.NilErr(t, err)
		if start, ok := token.(xml.StartElement); ok && start.Name == f.leaf {
			var value string
			be.NilErr(t, d.DecodeElement(&value, &start))
			return &value
		}
	}
}

func (f *configFixture) edit(t *testing.T, value *string) {
	t.Helper()
	op := rpc.EditConfig{Target: rpc.Candidate, Config: f.xml(t, value)}
	be.NilErr(t, op.Call(rpcContext(t), f.session))
}

func TestRWEditConfigDiscardChanges(t *testing.T) {
	forEachVersion(t, func(t *testing.T, capability string) {
		f := setupCandidate(t, capability)
		f.edit(t, f.after)
		be.DeepEqual(t, f.after, f.read(t, rpc.Candidate))
		be.DeepEqual(t, f.before, f.read(t, rpc.Running))
		be.NilErr(t, rpc.DiscardChanges{}.Call(rpcContext(t), f.session))
		be.DeepEqual(t, f.before, f.read(t, rpc.Candidate))
	})
}

func TestRWCancelCommit(t *testing.T) {
	forEachVersion(t, func(t *testing.T, capability string) {
		if !hasCapability(dut.caps, ":confirmed-commit:1.1") {
			t.Skip("DUT does not advertise confirmed-commit 1.1")
		}
		f := setupCandidate(t, capability)
		f.edit(t, f.after)
		be.NilErr(t, rpc.Commit{Confirmed: true, ConfirmTimeout: 60}.Call(rpcContext(t), f.session))
		be.DeepEqual(t, f.after, f.read(t, rpc.Running))
		be.NilErr(t, rpc.CancelCommit{}.Call(rpcContext(t), f.session))
		be.DeepEqual(t, f.before, f.read(t, rpc.Running))
	})
}

func (f *configFixture) commit(t *testing.T, value *string) {
	t.Helper()
	f.edit(t, value)
	be.NilErr(t, rpc.Commit{}.Call(rpcContext(t), f.session))
	be.DeepEqual(t, value, f.read(t, rpc.Running))
}

func TestRWCommit(t *testing.T) {
	forEachVersion(t, func(t *testing.T, capability string) {
		f := setupCandidate(t, capability)
		defer f.commit(t, f.before)
		f.commit(t, f.after)
	})
}

func (f *configFixture) save(t *testing.T, want *string) {
	t.Helper()
	be.NilErr(t, rpc.CopyConfig{Source: rpc.Running, Target: rpc.Startup}.Call(rpcContext(t), f.session))
	be.DeepEqual(t, want, f.read(t, rpc.Startup))
}

func setupStartup(t *testing.T, capability string) *configFixture {
	t.Helper()
	if !hasCapability(dut.caps, ":startup:1.0") {
		t.Skip("DUT does not advertise startup")
	}
	f := setupCandidate(t, capability)
	be.DeepEqual(t, f.before, f.read(t, rpc.Startup))
	return f
}

func (f *configFixture) restoreStartup(t *testing.T) {
	t.Helper()
	f.commit(t, f.before)
	f.save(t, f.before)
}

func TestRWCopyConfig(t *testing.T) {
	forEachVersion(t, func(t *testing.T, capability string) {
		f := setupStartup(t, capability)
		defer f.restoreStartup(t)
		f.commit(t, f.after)
		f.save(t, f.after)
	})
}

func TestRWDeleteConfig(t *testing.T) {
	// Deleting startup on SR Linux would factory reset the device.
	if os.Getenv("NETCONF_DUT_FLAVOR") != "netopeer2" {
		t.Skip("Netopeer2 only")
	}
	forEachVersion(t, func(t *testing.T, capability string) {
		f := setupStartup(t, capability)
		defer f.restoreStartup(t)
		f.commit(t, f.after)
		f.save(t, f.after)
		be.NilErr(t, rpc.DeleteConfig{Target: rpc.Startup}.Call(rpcContext(t), f.session))
		be.Zero(t, f.read(t, rpc.Startup))
	})
}
