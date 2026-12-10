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
			return fmt.Errorf("NETCONF readiness deadline: %w (last attempt: %v)", ctx.Err(), lastErr)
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

func setupSSH(t *testing.T, capability string) *netconf.Session {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), dut.rpcTimeout)
	defer cancel()
	var input, output io.Writer
	if os.Getenv("NETCONF_DUT_DEBUG") == "1" {
		input, output = newLogWriter("S:", t), newLogWriter("C:", t)
	}
	session, tr, err := connect(ctx, input, output, netconf.WithCapability(capability))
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

func TestSSH(t *testing.T) {
	for _, version := range []struct{ name, capability string }{
		{"1.0", netconf.CapNetConf10},
		{"1.1", netconf.CapNetConf11},
	} {
		t.Run(version.name, func(t *testing.T) {
			if !dut.caps.Has(version.capability) {
				t.Skipf("DUT does not advertise NETCONF %s", version.name)
			}
			t.Run("Hello", func(t *testing.T) {
				s := setupSSH(t, version.capability)
				for capability := range s.ServerCaps().All() {
					t.Log(capability)
				}
			})
			t.Run("Pool", func(t *testing.T) {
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
					netconf.WithCapability(version.capability),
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
			t.Run("GetConfig", func(t *testing.T) {
				s := setupSSH(t, version.capability)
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
			t.Run("EmptySubtree", func(t *testing.T) {
				s := setupSSH(t, version.capability)
				// RFC 6241 section 6.4.2: an empty subtree filter selects nothing.
				op := &rpc.Get{Filter: rpc.SubtreeFilter("")}
				data, err := op.Call(rpcContext(t), s)
				be.NilErr(t, err)
				be.Equal(t, "", strings.TrimSpace(string(data)))
			})
			t.Run("XPath", func(t *testing.T) {
				s := setupSSH(t, version.capability)
				if !hasCapability(s.ServerCaps(), ":xpath:1.0") {
					t.Skip("DUT does not advertise XPath")
				}
				op := rpc.GetConfig{Source: rpc.Running, Filter: rpc.XPathFilter("/*[false()]", nil)}
				data, err := op.Call(rpcContext(t), s)
				be.NilErr(t, err)
				be.Equal(t, "", strings.TrimSpace(string(data)))
			})
			t.Run("WithDefaults", func(t *testing.T) {
				s := setupSSH(t, version.capability)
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
			t.Run("RPCError", func(t *testing.T) {
				s := setupSSH(t, version.capability)
				data, err := (rpc.GetConfig{Source: "non-exist"}).Call(rpcContext(t), s)
				be.Zero(t, data)
				var rpcErr netconf.RPCError
				be.True(t, errors.As(err, &rpcErr))
				be.Nonzero(t, rpcErr.Tag)
				// An RPC error must not poison the next request on the session.
				_, err = (rpc.GetConfig{Source: rpc.Running}).Call(rpcContext(t), s)
				be.NilErr(t, err)
			})
			t.Run("ConcurrentRPCs", func(t *testing.T) {
				s := setupSSH(t, version.capability)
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
							if !errors.As(err, &rpcErr) {
								err = fmt.Errorf("request %d: expected RPC error, got %v", i, err)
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
			t.Run("JunosCommand", func(t *testing.T) {
				if os.Getenv("NETCONF_DUT_FLAVOR") != "junos" {
					t.Skip("Junos only")
				}
				s := setupSSH(t, version.capability)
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
		})
	}
}
