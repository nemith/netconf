package ssh

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/carlmjohnson/be"
	"golang.org/x/crypto/ssh"
	"nemith.io/netconf"
	"nemith.io/netconf/pool"
	"nemith.io/netconf/testutil"
	"nemith.io/netconf/transport"
)

type testServer struct {
	t               *testing.T // Add this field
	listener        net.Listener
	config          *ssh.ServerConfig
	wrapConn        func(net.Conn) net.Conn
	errCh           chan error
	RejectSubsystem bool
}

func newTestServer(t *testing.T) *testServer {
	t.Helper()

	_, priv, err := ed25519.GenerateKey(rand.Reader)
	be.NilErr(t, err)
	signer, err := ssh.NewSignerFromKey(priv)
	be.NilErr(t, err)

	config := &ssh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(signer)

	ln, err := net.Listen("tcp", "localhost:0")
	be.NilErr(t, err)

	return &testServer{
		t:        t,
		listener: ln,
		config:   config,
		errCh:    make(chan error, 1),
	}
}

func (s *testServer) Addr() string { return s.listener.Addr().String() }

func (s *testServer) Serve(handler func(ssh.Channel) error) {
	go func() {
		defer close(s.errCh)
		defer func() {
			if err := s.listener.Close(); err != nil {
				// We often ignore "use of closed network connection"
				// but logging it hurts nothing in verbose mode.
				s.t.Logf("testServer listener close: %v", err)
			}
		}()

		conn, err := s.listener.Accept()
		if err != nil {
			s.errCh <- fmt.Errorf("accept: %w", err)
			return
		}

		if s.wrapConn != nil {
			conn = s.wrapConn(conn)
		}
		_, chans, reqs, err := ssh.NewServerConn(conn, s.config)
		if err != nil {
			s.errCh <- fmt.Errorf("handshake: %w", err)
			return
		}
		go ssh.DiscardRequests(reqs)

		for newChannel := range chans {
			if newChannel.ChannelType() != "session" {
				err := newChannel.Reject(ssh.UnknownChannelType, "unknown channel type")
				if err != nil {
					s.t.Logf("failed to reject channel: %v", err)
				}
				continue
			}
			ch, reqs, err := newChannel.Accept()
			if err != nil {
				s.errCh <- fmt.Errorf("channel accept: %w", err)
				return
			}

			go func(in <-chan *ssh.Request) {
				for req := range in {
					// In a real server we'd check payload == "netconf",
					// but for tests accepting any subsystem is fine.
					if req.Type == "subsystem" {
						if err := req.Reply(!s.RejectSubsystem, nil); err != nil {
							s.t.Logf("failed to reply to subsystem req: %v", err)
						}
					}
				}
			}(reqs)

			if err := handler(ch); err != nil {
				s.errCh <- err
			}
			return
		}
	}()
}

func (s *testServer) Wait(t *testing.T) error {
	t.Helper()
	err := <-s.errCh
	return err
}

func TestTransport_Dial(t *testing.T) {
	srv := newTestServer(t)
	var serverSeen []byte

	srv.Serve(func(ch ssh.Channel) error {
		if _, err := io.WriteString(ch, "muffins]]>]]>"); err != nil {
			return err
		}

		var err error
		serverSeen, err = io.ReadAll(ch)
		return err
	})

	config := &ssh.ClientConfig{HostKeyCallback: ssh.InsecureIgnoreHostKey()}
	tr, err := Dial(context.Background(), "tcp", srv.Addr(), config)
	be.NilErr(t, err)

	r, err := tr.MsgReader()
	be.NilErr(t, err)
	greeting, _ := io.ReadAll(r)
	be.Equal(t, "muffins", string(greeting))

	w, err := tr.MsgWriter()
	be.NilErr(t, err)

	out := "a man a plan a canal panama"
	_, err = io.WriteString(w, out)
	be.NilErr(t, err)

	err = w.Close()
	be.NilErr(t, err)

	err = tr.Close()
	be.NilErr(t, err)

	be.NilErr(t, srv.Wait(t))
	be.Equal(t, "a man a plan a canal panama]]>]]>", string(serverSeen))
}

func TestTransport_Dial_NetworkFailure(t *testing.T) {
	// Try to dial a port that is definitely closed (port 1 on localhost)
	config := &ssh.ClientConfig{HostKeyCallback: ssh.InsecureIgnoreHostKey()}

	// Use a short timeout so the test is fast
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	tr, err := Dial(ctx, "tcp", "127.0.0.1:1", config)

	be.Nonzero(t, err)
	be.Zero(t, tr)
	// Assert it's a network error
	be.In(t, "connection refused", err.Error())
}

func TestTransport_Dial_AuthFailure(t *testing.T) {
	srv := newTestServer(t)
	// Force the server to require a password, but provide none
	srv.config.NoClientAuth = false
	srv.config.PasswordCallback = func(conn ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
		return nil, fmt.Errorf("password rejected")
	}

	// We don't need srv.Serve here because the handshake will fail
	// before the handler is ever reached.
	// But we must start the listener loop:
	srv.Serve(func(ch ssh.Channel) error { return nil })

	config := &ssh.ClientConfig{
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		// No Auth methods provided = Auth Failure
	}

	tr, err := Dial(context.Background(), "tcp", srv.Addr(), config)

	be.Nonzero(t, err)
	be.Zero(t, tr)
	be.True(t, err != nil && strings.Contains(err.Error(), "unable to authenticate"))

	// For some reason ErrorsIs doesn't work here despite ssh.ErrNoAuth existing.
	err = srv.Wait(t)
	be.True(t, err != nil && strings.Contains(err.Error(), "no auth passed yet"))
}

func TestTransport_DrainsStderr(t *testing.T) {
	for _, managed := range []bool{true, false} {
		t.Run(fmt.Sprintf("managed=%t", managed), func(t *testing.T) {
			srv := newTestServer(t)
			srv.Serve(func(ch ssh.Channel) error {
				// More than the channel's flow-control window.
				if _, err := ch.Stderr().Write(make([]byte, 4<<20)); err != nil {
					return err
				}
				_, err := io.WriteString(ch, "muffins]]>]]>")
				return err
			})

			client, err := ssh.Dial("tcp", srv.Addr(), &ssh.ClientConfig{HostKeyCallback: ssh.InsecureIgnoreHostKey()})
			be.NilErr(t, err)
			defer func() { _ = client.Close() }()
			// Unblock the test if the message never arrives.
			defer time.AfterFunc(5*time.Second, func() { _ = client.Close() }).Stop()

			tr, err := newTransport(client, managed)
			be.NilErr(t, err)
			r, err := tr.MsgReader()
			be.NilErr(t, err)
			got, err := io.ReadAll(r)
			be.NilErr(t, err)
			be.Equal(t, "muffins", string(got))
			be.NilErr(t, srv.Wait(t))
		})
	}
}

func TestTransport_DialContextCancel(t *testing.T) {
	// Standard hanging listener pattern (no changes needed here)
	ln, err := net.Listen("tcp", "localhost:0")
	be.NilErr(t, err)
	defer func() {
		if err := ln.Close(); err != nil {
			t.Logf("failed to close listener: %v", err)
		}
	}()

	go func() {
		conn, _ := ln.Accept()
		if conn != nil {
			if _, err := io.Copy(io.Discard, conn); err != nil {
				t.Logf("failed to copy from conn: %v", err)
			}
		}
	}()

	config := &ssh.ClientConfig{HostKeyCallback: ssh.InsecureIgnoreHostKey()}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err = Dial(ctx, "tcp", ln.Addr().String(), config)

	be.True(t, errors.Is(err, context.DeadlineExceeded))
	be.True(t, time.Since(start) <= 200*time.Millisecond)
}

func TestTransport_DialContextCancelAfterSuccess(t *testing.T) {
	srv := newTestServer(t)
	srv.Serve(func(ch ssh.Channel) error {
		_, err := io.Copy(ch, ch)
		return err
	})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	config := &ssh.ClientConfig{HostKeyCallback: ssh.InsecureIgnoreHostKey()}
	tr, err := Dial(ctx, "tcp", srv.Addr(), config)
	be.NilErr(t, err)
	cancel()
	t.Cleanup(func() {
		_ = tr.Close()
		be.NilErr(t, srv.Wait(t))
	})

	w, err := tr.MsgWriter()
	be.NilErr(t, err)
	_, err = io.WriteString(w, "<get/>")
	be.NilErr(t, err)
	be.NilErr(t, w.Close())
	r, err := tr.MsgReader()
	be.NilErr(t, err)
	reply, err := io.ReadAll(r)
	be.NilErr(t, err)
	be.NilErr(t, r.Close())
	be.Equal(t, "<get/>", string(reply))
}

func TestTransport_Dial_SubsystemFails(t *testing.T) {
	srv := newTestServer(t)
	srv.RejectSubsystem = true

	srv.Serve(func(ch ssh.Channel) error {
		_, err := io.ReadAll(ch)
		return err
	})

	config := &ssh.ClientConfig{HostKeyCallback: ssh.InsecureIgnoreHostKey()}

	tr, err := Dial(context.Background(), "tcp", srv.Addr(), config)

	// Dial should fail because the subsystem request was rejected
	be.Nonzero(t, err)
	be.Zero(t, tr)

	// Ensure the server finishes cleanly (client should close connection on error)
	be.NilErr(t, srv.Wait(t))
}

func TestTransport_NewTransport_SubsystemFails(t *testing.T) {
	srv := newTestServer(t)
	srv.RejectSubsystem = true
	closed := make(chan struct{})
	srv.Serve(func(ch ssh.Channel) error {
		defer close(closed)
		_, err := io.Copy(io.Discard, ch)
		return err
	})

	config := &ssh.ClientConfig{HostKeyCallback: ssh.InsecureIgnoreHostKey()}
	client, err := ssh.Dial("tcp", srv.Addr(), config)
	be.NilErr(t, err)
	t.Cleanup(func() {
		_ = client.Close()
		be.NilErr(t, srv.Wait(t))
	})

	tr, err := NewTransport(client)
	be.Nonzero(t, err)
	be.Zero(t, tr)
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("failed subsystem request left the SSH session open")
	}

	_, _, err = client.SendRequest("keepalive@openssh.com", true, nil)
	be.NilErr(t, err)
}

// Stall the SSH close acknowledgement itself. Pausing just the NETCONF
// handler would still let the SSH multiplexer answer channel close.
type stalledConn struct {
	net.Conn
	stall, resume <-chan struct{}
}

func (c stalledConn) Write(p []byte) (int, error) {
	select {
	case <-c.stall:
		<-c.resume
	default:
	}
	return c.Conn.Write(p)
}

func TestStalledReply(t *testing.T) {
	for _, tc := range []struct {
		owner, stage string
	}{
		{"shared", "hello"},
		{"shared", "Call"},
		{"shared", "Close"},
		{"managed", "Call"},
	} {
		t.Run(tc.owner+"/"+tc.stage, func(t *testing.T) {
			t.Parallel()
			stall, resume := make(chan struct{}), make(chan struct{})
			unblock := sync.OnceFunc(func() { close(resume) })
			srv := newTestServer(t)
			srv.wrapConn = func(c net.Conn) net.Conn { return stalledConn{c, stall, resume} }
			srv.Serve(func(ch ssh.Channel) error {
				peer := transport.NewFramer(ch, ch)
				r, err := peer.MsgReader()
				if err != nil {
					return err
				}
				if err := r.Close(); err != nil {
					return err
				}
				if tc.stage != "hello" {
					const hello = `<hello xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">
<capabilities><capability>urn:ietf:params:netconf:base:1.0</capability></capabilities>
<session-id>42</session-id></hello>]]>]]>`
					if _, err := io.WriteString(ch, hello); err != nil {
						return err
					}
					r, err := peer.MsgReader()
					if err != nil {
						return err
					}
					req, err := io.ReadAll(r)
					if err := errors.Join(err, r.Close()); err != nil {
						return err
					}
					// Deliver the envelope but withhold the frame terminator.
					reply := testutil.OKReply(testutil.ExtractMessageID(string(req)))
					if _, err := io.WriteString(ch, reply+strings.Repeat(" ", 5000)); err != nil {
						return err
					}
				}
				close(stall)
				return nil
			})

			cfg := &ssh.ClientConfig{HostKeyCallback: ssh.InsecureIgnoreHostKey()}
			var tr *Transport
			var err error
			if tc.owner == "managed" {
				tr, err = Dial(t.Context(), "tcp", srv.Addr(), cfg)
			} else {
				client, dialErr := ssh.Dial("tcp", srv.Addr(), cfg)
				be.NilErr(t, dialErr)
				tr, err = NewTransport(client)
			}
			be.NilErr(t, err)
			defer func() {
				unblock()
				_ = tr.c.Close()
				be.NilErr(t, srv.Wait(t))
			}()
			const timeout = 250 * time.Millisecond
			defer time.AfterFunc(2*time.Second, func() {
				t.Error("timed out waiting for local read to unblock")
				unblock()
			}).Stop()
			s, err := netconf.NewSession(tr, netconf.WithHelloTimeout(timeout), netconf.WithLogger(nil))
			if tc.stage != "hello" {
				be.NilErr(t, err)
				ctx, cancel := context.WithTimeout(t.Context(), timeout)
				defer cancel()
				if tc.stage == "Call" {
					err = s.Call(ctx, netconf.RawXML("<get/>"), nil)
				} else {
					err = s.Close(ctx)
				}
				select {
				case <-s.Done():
				default:
					t.Fatal("session did not shut down during the partial reply")
				}
			}
			be.True(t, errors.Is(err, context.DeadlineExceeded))
			if tc.owner == "shared" {
				// The caller's client must still support other requests.
				unblock()
				_, _, err = tr.c.SendRequest("keepalive@netconf.test", true, nil)
				be.NilErr(t, err)
			}
		})
	}
}

// blockedWriteConn acts like a peer that stopped reading: once stalled, writes
// block until the connection is closed.
type blockedWriteConn struct {
	net.Conn
	stall   <-chan struct{}
	blocked chan struct{}
	closed  chan struct{}
	once    sync.Once
}

func (c *blockedWriteConn) Write(p []byte) (int, error) {
	select {
	case <-c.stall:
		select {
		case c.blocked <- struct{}{}:
		default:
		}
		<-c.closed
		return 0, net.ErrClosed
	default:
		return c.Conn.Write(p)
	}
}

func (c *blockedWriteConn) Close() error {
	c.once.Do(func() { close(c.closed) })
	return c.Conn.Close()
}

func TestManagedCloseInterruptsBlockedWrite(t *testing.T) {
	srv := newTestServer(t)
	srv.Serve(func(ch ssh.Channel) error {
		_, _ = io.Copy(io.Discard, ch)
		return nil
	})

	raw, err := net.Dial("tcp", srv.Addr())
	be.NilErr(t, err)
	stall := make(chan struct{})
	conn := &blockedWriteConn{
		Conn:    raw,
		stall:   stall,
		blocked: make(chan struct{}, 1),
		closed:  make(chan struct{}),
	}
	defer func() { _ = conn.Close() }()
	cfg := &ssh.ClientConfig{HostKeyCallback: ssh.InsecureIgnoreHostKey()}
	sshConn, chans, reqs, err := ssh.NewClientConn(conn, srv.Addr(), cfg)
	be.NilErr(t, err)
	tr, err := newTransport(ssh.NewClient(sshConn, chans, reqs), true)
	be.NilErr(t, err)

	r, err := tr.MsgReader()
	be.NilErr(t, err)
	w, err := tr.MsgWriter()
	be.NilErr(t, err)
	close(stall)
	done := make(chan string, 3)
	go func() {
		_, _ = io.ReadAll(r)
		done <- "read"
	}()
	go func() {
		_, _ = io.WriteString(w, strings.Repeat("x", 64*1024))
		done <- "write"
	}()

	timeout := time.After(2 * time.Second)
	select {
	case <-conn.blocked:
	case <-timeout:
		t.Fatal("write did not reach the stalled connection")
	}
	go func() {
		_ = tr.Close()
		done <- "close"
	}()
	finished := make(map[string]struct{})
	for range cap(done) {
		select {
		case op := <-done:
			finished[op] = struct{}{}
		case <-timeout:
			t.Fatalf("still blocked after Close; finished: %v", finished)
		}
	}
	be.NilErr(t, srv.Wait(t))
}

func TestSharedBlockedWriteReleasesPool(t *testing.T) {
	const hello = `<hello xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">
<capabilities><capability>urn:ietf:params:netconf:base:1.0</capability></capabilities>
<session-id>42</session-id></hello>`
	srv := newTestServer(t)
	srv.Serve(func(ch ssh.Channel) error {
		if _, err := io.WriteString(ch, hello+"]]>]]>"); err != nil {
			return err
		}
		_, _ = io.Copy(io.Discard, ch)
		return nil
	})

	raw, err := net.Dial("tcp", srv.Addr())
	be.NilErr(t, err)
	stall := make(chan struct{})
	conn := &blockedWriteConn{
		Conn:    raw,
		stall:   stall,
		blocked: make(chan struct{}, 1),
		closed:  make(chan struct{}),
	}
	defer func() { _ = conn.Close() }()
	cfg := &ssh.ClientConfig{HostKeyCallback: ssh.InsecureIgnoreHostKey()}
	sshConn, chans, reqs, err := ssh.NewClientConn(conn, srv.Addr(), cfg)
	be.NilErr(t, err)
	client := ssh.NewClient(sshConn, chans, reqs)

	opened := 0
	p := pool.New(func(context.Context) (transport.Transport, error) {
		opened++
		if opened == 1 {
			return NewTransport(client)
		}
		return testutil.NewTransport(func(req string) []string {
			if strings.Contains(req, "<hello") {
				return []string{hello}
			}
			return []string{testutil.OKReply(testutil.ExtractMessageID(req))}
		}), nil
	}, pool.WithSessionOptions(netconf.WithLogger(nil)))
	s, err := p.Acquire(t.Context())
	be.NilErr(t, err)
	s.Release()

	close(stall)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	result := make(chan error, 1)
	go func() {
		result <- p.Call(ctx, netconf.RawXML("<x>"+strings.Repeat("x", 64*1024)+"</x>"), nil)
	}()
	select {
	case <-conn.blocked:
	case <-ctx.Done():
		t.Fatal("write did not reach the stalled connection")
	}
	<-ctx.Done()
	// Pool.Call releases the session before returning. Neither step should
	// wait for the SSH channel close on the stalled connection.
	select {
	case err := <-result:
		be.True(t, errors.Is(err, context.DeadlineExceeded))
	case <-time.After(150 * time.Millisecond):
		t.Fatal("Pool.Call waited for SSH cleanup after its deadline")
	}

	// The shared connection is still open and its write is still blocked.
	ctx, cancelNext := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancelNext()
	be.NilErr(t, p.Call(ctx, netconf.RawXML("<get/>"), nil))
	be.NilErr(t, p.Close(ctx))
	select {
	case <-conn.closed:
		t.Fatal("closing the transport closed the caller's connection")
	default:
	}
}

func TestTransport_MultipleMessages(t *testing.T) {
	srv := newTestServer(t)
	var serverSeen []byte

	srv.Serve(func(ch ssh.Channel) error {
		_, err := io.WriteString(ch, "muffins]]>]]>")
		if err != nil {
			return err
		}

		serverSeen, err = io.ReadAll(ch)
		return err
	})

	config := &ssh.ClientConfig{HostKeyCallback: ssh.InsecureIgnoreHostKey()}
	tr, err := Dial(context.Background(), "tcp", srv.Addr(), config)
	be.NilErr(t, err)

	r, _ := tr.MsgReader()
	_, err = io.ReadAll(r) // Clear greeting
	be.NilErr(t, err)

	w, _ := tr.MsgWriter()
	_, err = io.WriteString(w, "msg1")
	be.NilErr(t, err)

	err = w.Close()
	be.NilErr(t, err)

	w, _ = tr.MsgWriter()
	_, err = io.WriteString(w, "msg2")
	be.NilErr(t, err)

	err = w.Close()
	be.NilErr(t, err)

	err = tr.Close()
	be.NilErr(t, err)

	be.NilErr(t, srv.Wait(t))

	be.Equal(t, "msg1]]>]]>msg2]]>]]>", string(serverSeen))
}

// newDrainingTransport keeps the peer reading until the client shuts down.
func newDrainingTransport(t *testing.T) *Transport {
	t.Helper()
	srv := newTestServer(t)
	srv.Serve(func(ch ssh.Channel) error {
		_, err := io.Copy(io.Discard, ch)
		return err
	})

	config := &ssh.ClientConfig{HostKeyCallback: ssh.InsecureIgnoreHostKey()}
	tr, err := Dial(t.Context(), "tcp", srv.Addr(), config)
	be.NilErr(t, err)
	t.Cleanup(func() {
		// Close the connection directly so cleanup does not add another call
		// to the transport method under test.
		_ = tr.c.Close()
		be.NilErr(t, srv.Wait(t))
	})
	return tr
}

func TestTransport_ConcurrentClose(t *testing.T) {
	tr := newDrainingTransport(t)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			<-start
			// A peer may already have disconnected; the regression is the
			// unsynchronized SSH CloseWrite calls, detected by go test -race.
			_ = tr.Close()
		})
	}
	close(start)
	wg.Wait()
}

func TestTransport_CloseDuringFlush(t *testing.T) {
	for _, framing := range []string{"marked", "chunked"} {
		t.Run(framing, func(t *testing.T) {
			tr := newDrainingTransport(t)
			if framing == "chunked" {
				tr.Upgrade()
			}
			w, err := tr.MsgWriter()
			be.NilErr(t, err)
			// Keep the message buffered so writer.Close performs the SSH write.
			_, err = io.WriteString(w, "<get/>")
			be.NilErr(t, err)

			start := make(chan struct{})
			var wg sync.WaitGroup
			wg.Go(func() {
				<-start
				_ = w.Close()
			})
			wg.Go(func() {
				<-start
				_ = tr.Close()
			})
			close(start)
			wg.Wait()
			// Either operation may observe a closed connection. Regardless of
			// that outcome, flushing and closing must be free of data races.
		})
	}
}

func TestTransport_CloseDuringBlockedWrite(t *testing.T) {
	for _, ownership := range []string{"managed", "shared"} {
		t.Run(ownership, func(t *testing.T) {
			srv := newTestServer(t)
			started := make(chan struct{})
			release := make(chan struct{})
			srv.Serve(func(ch ssh.Channel) error {
				var first [1]byte
				if _, err := io.ReadFull(ch, first[:]); err != nil {
					return err
				}
				close(started)
				// Stop reading so the write exceeds the SSH receive window.
				<-release
				return nil
			})

			config := &ssh.ClientConfig{HostKeyCallback: ssh.InsecureIgnoreHostKey()}
			var tr *Transport
			var err error
			if ownership == "managed" {
				tr, err = Dial(t.Context(), "tcp", srv.Addr(), config)
				be.NilErr(t, err)
			} else {
				client, err := ssh.Dial("tcp", srv.Addr(), config)
				be.NilErr(t, err)
				t.Cleanup(func() { _ = client.Close() })
				tr, err = NewTransport(client)
				be.NilErr(t, err)
			}
			t.Cleanup(func() {
				_ = tr.c.Close()
				close(release)
				be.NilErr(t, srv.Wait(t))
			})

			w, err := tr.MsgWriter()
			be.NilErr(t, err)
			writeDone := make(chan error, 1)
			go func() {
				// x/crypto/ssh advertises a 2 MiB receive window.
				_, err := w.Write(make([]byte, 4<<20))
				writeDone <- errors.Join(err, w.Close())
			}()
			select {
			case <-started:
			case <-time.After(5 * time.Second):
				t.Fatal("peer did not receive the start of the message")
			}
			select {
			case err := <-writeDone:
				t.Fatalf("write finished before transport close: %v", err)
			default:
			}

			closeDone := make(chan error, 1)
			go func() { closeDone <- tr.Close() }()
			select {
			case err := <-closeDone:
				be.NilErr(t, err)
			case <-time.After(5 * time.Second):
				t.Fatal("transport close blocked behind the write")
			}
			select {
			case err := <-writeDone:
				be.Nonzero(t, err)
			case <-time.After(5 * time.Second):
				t.Fatal("transport close did not unblock the write")
			}

			if ownership == "shared" {
				// The server rejects global requests, but a successful exchange
				// proves closing the channel preserved the caller's connection.
				ok, _, err := tr.c.SendRequest("keepalive@netconf.test", true, nil)
				be.NilErr(t, err)
				be.False(t, ok)
			}
		})
	}
}
