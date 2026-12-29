package netconf

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"github.com/carlmjohnson/be"
	"nemith.io/netconf/testutil"
	"nemith.io/netconf/transport"
)

const (
	helloGood = `
<hello xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">
  <capabilities>
	<capability>urn:ietf:params:netconf:base:1.0</capability>
	<capability>urn:ietf:params:netconf:base:1.1</capability>
  </capabilities>
  <session-id>42</session-id>
</hello>`

	helloBadXML = `
<hello xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">
  <capabilities//>
</hello>`

	helloNoSessID = `
<hello xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">
  <capabilities>
	<capability>urn:ietf:params:netconf:base:1.0</capability>
	<capability>urn:ietf:params:netconf:base:1.1</capability>
  </capabilities>
</hello>`

	helloNoCaps = `
<hello xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">
  <capabilities></capabilities>
  <session-id>42</session-id>
</hello>`
)

// echoHandler responds to hello and RPCs with appropriate replies
func echoHandler(req string) []string {
	// Check if it's a hello message (no message-id)
	if strings.Contains(req, "<hello") {
		return []string{helloGood}
	}
	// Otherwise it's an RPC - extract message-id and reply
	msgID := testutil.ExtractMessageID(req)
	if msgID != "" {
		return []string{testutil.OKReply(msgID)}
	}
	return nil
}

func TestHello(t *testing.T) {
	tt := []struct {
		name        string
		serverHello string
		shouldError bool
		wantID      uint64
	}{
		{"good", helloGood, false, 42},
		{"bad xml", helloBadXML, true, 0},
		{"no capabilities", helloNoCaps, true, 0},
		{"no session-id", helloNoSessID, true, 0},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			tr := testutil.NewTransport(func(req string) []string {
				return []string{tc.serverHello}
			})
			sess := newSession(tr)

			err := sess.handshake(context.Background())
			if !tc.shouldError {
				be.NilErr(t, err)
			}

			be.Equal(t, 1, len(tr.Outputs()))
			be.Equal(t, tc.wantID, sess.sessionID)
		})
	}
}

func TestWithCapability(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	customCaps := []string{"urn:custom:cap:1.0", "urn:custom:cap:2.0"}
	session, err := NewSession(tt, WithCapability(customCaps...))
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()

	// Verify custom capabilities were set
	be.True(t, session.ClientCapabilities().Has("urn:custom:cap:1.0"))
	be.True(t, session.ClientCapabilities().Has("urn:custom:cap:2.0"))
	be.False(t, session.ClientCapabilities().Has(CapNetConf10))
}

func TestWithLogger(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	// Create a custom logger that writes to a buffer
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))

	session, err := NewSession(tt, WithLogger(logger))
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()
	be.Equal(t, logger, session.logger)
}

func TestWithLoggerNil(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	// Nil logger should become DiscardHandler
	session, err := NewSession(tt, WithLogger(nil))
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()
	be.Nonzero(t, session.logger)
}

func TestWithNotifHandlerInterface(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	// Test with interface-based handler
	handler := &testNotifHandler{}
	session, err := NewSession(tt, WithNotifHandler(handler))
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()
	be.Nonzero(t, session.notifHandler)
}

type testNotifHandler struct {
	calls int
}

func (h *testNotifHandler) HandleNotification(ctx context.Context, msg *Message) {
	h.calls++
	_ = msg.Close()
}

func TestMultipleOptions(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	customCaps := []string{"urn:custom:cap:1.0"}
	handler := &testNotifHandler{}

	session, err := NewSession(tt,
		WithCapability(customCaps...),
		WithLogger(logger),
		WithNotifHandler(handler),
	)
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()

	be.True(t, session.ClientCapabilities().Has("urn:custom:cap:1.0"))
	be.Equal(t, logger, session.logger)
	be.Nonzero(t, session.notifHandler)
}

func TestNewSession(t *testing.T) {
	tt := testutil.NewTransport(nil)
	session := newSession(tt)

	be.Nonzero(t, session)
	be.Nonzero(t, session.tr)
	be.Nonzero(t, session.clientCaps)
	be.Equal(t, 0, len(session.reqs))
	be.Nonzero(t, session.notifCtx)
	be.Nonzero(t, session.notifCancel)
	be.Nonzero(t, session.logger)
	be.Equal(t, uint64(0), session.sessionID)
}

func TestNewSessionSuccess(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	session, err := NewSession(tt)
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()
	be.Nonzero(t, session)

	be.Equal(t, uint64(42), session.sessionID)
	be.Nonzero(t, session.serverCaps)
	be.True(t, session.ServerCapabilities().Has(CapNetConf10))
}

func TestNewSessionHandshakeFailure(t *testing.T) {
	tt := testutil.NewTransport(func(req string) []string {
		return []string{helloBadXML}
	})

	session, err := NewSession(tt)
	be.Nonzero(t, err)
	be.Zero(t, session)

	// Transport should be closed on error
	be.True(t, tt.Closed())
}

func TestNewSessionContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		tr := testutil.NewTransport(echoHandler)
		_, err := NewSessionContext(ctx, tr)
		be.True(t, errors.Is(err, context.Canceled))
		be.True(t, tr.Closed())
		be.Equal(t, 0, len(tr.Outputs()))

		ctx, cancel = context.WithCancel(t.Context())
		defer cancel()
		tr = testutil.NewTransport(echoHandler)
		s, err := NewSessionContext(ctx, tr, WithLogger(nil))
		be.NilErr(t, err)
		cancel()
		synctest.Wait()
		be.NilErr(t, s.Call(t.Context(), "<get/>", nil))
		select {
		case <-s.Done():
			t.Fatal("handshake context cancellation closed the session")
		default:
		}
		be.NilErr(t, s.Close(t.Context()))
		<-s.Done()
	})
}

func TestNextMessageID(t *testing.T) {
	tt := testutil.NewTransport(nil)
	session := newSession(tt)

	// Should start at 1 and increment
	id1 := session.nextMessageID()
	id2 := session.nextMessageID()
	id3 := session.nextMessageID()

	be.Equal(t, "1", id1)
	be.Equal(t, "2", id2)
	be.Equal(t, "3", id3)
}

func TestPrepareWithoutMessageID(t *testing.T) {
	tt := testutil.NewTransport(nil)
	session := newSession(tt)

	rpc := &RPC{Operation: "test"}
	prepared := session.Prepare(rpc)

	be.Nonzero(t, len(prepared.MessageID))
	be.Equal(t, "1", prepared.MessageID)
}

func TestPrepareWithMessageID(t *testing.T) {
	tt := testutil.NewTransport(nil)
	session := newSession(tt)

	rpc := &RPC{Operation: "test", MessageID: "custom-id"}
	prepared := session.Prepare(rpc)

	be.Equal(t, "custom-id", prepared.MessageID)
}

func TestPrepareDoesNotMutate(t *testing.T) {
	tt := testutil.NewTransport(nil)
	session := newSession(tt)

	rpc := &RPC{Operation: "test"}
	prepared := session.Prepare(rpc)

	// Original should not have message ID
	be.Equal(t, 0, len(rpc.MessageID))
	// Prepared should have message ID
	be.Nonzero(t, len(prepared.MessageID))
}

func TestDoSuccess(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	session, err := NewSession(tt)
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()

	rpc := NewRPC("test-op")
	ctx := context.Background()
	msg, err := session.Do(ctx, rpc)

	be.NilErr(t, err)
	be.Nonzero(t, msg)
	defer func() {
		_ = msg.Close()
	}()

	be.Equal(t, "1", msg.MessageID())
}

func TestReplyMessageIDNamespace(t *testing.T) {
	for _, tc := range []struct {
		name  string
		attrs string
	}{
		{"extension first", `x:message-id="metadata" message-id="%s"`},
		{"extension last", `message-id="%s" x:message-id="metadata"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tr := testutil.NewTransport(func(req string) []string {
				if strings.Contains(req, "<hello") {
					return []string{helloGood}
				}
				id := testutil.ExtractMessageID(req)
				const start = `<rpc-reply xmlns="urn:ietf:params:xml:ns:netconf:base:1.0" xmlns:x="urn:example" `
				return []string{start + fmt.Sprintf(tc.attrs, id) + `><data>result</data></rpc-reply>`}
			})
			defer func() { _ = tr.Close() }()
			s, err := NewSession(tr)
			be.NilErr(t, err)
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()

			type reply struct {
				RPCReply
				Extension string `xml:"urn:example message-id,attr"`
				Data      string `xml:"data"`
			}
			var got reply
			be.NilErr(t, s.Call(ctx, "get", &got))
			be.Equal(t, "1", got.MessageID)
			be.Equal(t, "metadata", got.Extension)
			be.Equal(t, "result", got.Data)

			msg, err := s.Do(ctx, NewRPC("get"))
			be.NilErr(t, err)
			be.Equal(t, "2", msg.MessageID())
			var streamed reply
			be.NilErr(t, msg.Decode(&streamed))
			be.Equal(t, "2", streamed.MessageID)
			be.Equal(t, "metadata", streamed.Extension)
			be.Equal(t, "result", streamed.Data)
		})
	}
}

func TestRPCReplyAttributes(t *testing.T) {
	tr := testutil.NewTransport(func(req string) []string {
		if strings.Contains(req, "<hello") {
			return []string{helloGood}
		}
		id := testutil.ExtractMessageID(req)
		return []string{`<rpc-reply xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"
			xmlns:x="urn:example" message-id="` + id + `" trace="abc" x:request-id="123">
			<data trace="child">result</data></rpc-reply>`}
	})
	defer func() { _ = tr.Close() }()
	s, err := NewSession(tr)
	be.NilErr(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	type reply struct {
		RPCReply
		Trace string `xml:"trace,attr"`
		Data  string `xml:"data"`
	}
	xmlns := xml.Attr{Name: xml.Name{Local: "xmlns"}, Value: NetconfNamespace}
	prefix := xml.Attr{Name: xml.Name{Space: "xmlns", Local: "x"}, Value: "urn:example"}
	requestID := xml.Attr{Name: xml.Name{Space: "urn:example", Local: "request-id"}, Value: "123"}
	unmatched := []xml.Attr{requestID}

	var got reply
	be.NilErr(t, s.Call(ctx, "get", &got))
	be.Equal(t, "1", got.MessageID)
	be.Equal(t, "abc", got.Trace)
	be.Equal(t, "result", got.Data)
	be.AllEqual(t, unmatched, got.Attributes)

	msg, err := s.Do(ctx, NewRPC("get"))
	be.NilErr(t, err)
	be.AllEqual(t, []xml.Attr{
		xmlns, prefix,
		{Name: xml.Name{Local: "message-id"}, Value: "2"},
		{Name: xml.Name{Local: "trace"}, Value: "abc"},
		requestID,
	}, msg.Attributes)
	var streamed reply
	be.NilErr(t, msg.Decode(&streamed))
	be.Equal(t, "2", streamed.MessageID)
	be.Equal(t, "abc", streamed.Trace)
	be.Equal(t, "result", streamed.Data)
	be.AllEqual(t, unmatched, streamed.Attributes)
}

func TestDoDuplicateMessageID(t *testing.T) {
	tt := testutil.NewTransport(nil)
	session := newSession(tt)

	rpc := &RPC{Operation: "test", MessageID: "duplicate-id"}

	// First request should register
	ctx := context.Background()

	// Create a pending request manually
	session.mu.Lock()
	session.reqs["duplicate-id"] = &pendingResp{
		msg: make(chan *Message, 1),
	}
	session.mu.Unlock()

	// Second request with same ID should fail
	_, err := session.Do(ctx, rpc)
	be.Nonzero(t, err)
	be.In(t, "already pending", err.Error())
}

func TestDoEarlyReply(t *testing.T) {
	for _, sendErr := range []error{nil, io.ErrShortWrite} {
		name := "success"
		if sendErr != nil {
			name = "send failure"
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				tr := testutil.NewTransport(nil)
				s := newSession(tr, WithLogger(nil))
				defer func() { _ = tr.Close() }()
				defer s.shutdown(ErrClosed)
				go s.recvLoop()

				rpc := &RPC{MessageID: "42", Operation: RawXML("<get/>")}
				call := func(ctx context.Context) <-chan error {
					done := make(chan error, 1)
					go func() {
						msg, err := s.Do(ctx, rpc)
						if err == nil {
							err = msg.Close()
						}
						done <- err
					}()
					return done
				}

				// The peer replies before the sender reports the flush result.
				first := call(context.Background())
				write := <-s.outQ
				tr.Push(testutil.OKReply("42"))
				synctest.Wait()

				if sendErr == nil {
					// The original Do still owns the ID during delivery.
					ctx, cancel := context.WithTimeout(t.Context(), time.Second)
					defer cancel()
					_, err := s.Do(ctx, rpc)
					be.Nonzero(t, err)
					be.In(t, "already pending", err.Error())
				}
				write.done <- sendErr
				be.True(t, errors.Is(<-first, sendErr))

				// Once Do returns, the same ID and receive loop must be usable
				// even if the first caller never cancels its context.
				ctx, cancel := context.WithTimeout(t.Context(), time.Second)
				defer cancel()
				next := call(ctx)
				(<-s.outQ).done <- nil
				tr.Push(testutil.OKReply("42"))
				be.NilErr(t, <-next)
			})
		})
	}
}

func TestCanceledDoDoesNotStrandReply(t *testing.T) {
	for _, shutdown := range []bool{false, true} {
		name := "context canceled"
		if shutdown {
			name = "session shutdown"
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				tr := testutil.NewTransport(nil)
				s := newSession(tr, WithLogger(nil))
				defer s.notifCancel()
				ctx := context.Background()
				cancel := func() {}
				if !shutdown {
					ctx, cancel = context.WithCancel(ctx)
				}
				defer cancel()
				doDone := make(chan error, 1)
				go func() {
					_, err := s.Do(ctx, &RPC{MessageID: "42", Operation: RawXML("<get/>")})
					doDone <- err
				}()

				// Take the queued write but withhold its completion. A real peer can
				// reply before the send goroutine has reported a successful flush.
				<-s.outQ
				pending := s.reqs["42"]
				defer func() {
					// Also clean up if testing an implementation that strands a reply.
					select {
					case msg := <-pending.msg:
						if msg != nil {
							_ = msg.Close()
						}
					default:
					}
				}()
				tr.Push(testutil.OKReply("42"))
				recvDone := make(chan error, 1)
				go func() { recvDone <- s.recvMsg(make([]byte, 4096)) }()
				synctest.Wait()

				wantErr := context.Canceled
				var wantRecvErr error
				if shutdown {
					closeCtx, cancelClose := context.WithTimeout(context.Background(), time.Second)
					defer cancelClose()
					be.True(t, errors.Is(s.Close(closeCtx), context.DeadlineExceeded))
					be.NilErr(t, ctx.Err())
					be.True(t, tr.Closed())
					wantErr = ErrClosed
					wantRecvErr = ErrClosed
				} else {
					cancel()
				}
				be.True(t, errors.Is(<-doDone, wantErr))
				synctest.Wait()
				released := false
				select {
				case err := <-recvDone:
					be.True(t, errors.Is(err, wantRecvErr))
					released = true
				default:
				}
				be.True(t, released)
			})
		})
	}
}

func TestDoContextCanceled(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	session, err := NewSession(tt)
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	rpc := NewRPC("test-op")
	msg, err := session.Do(ctx, rpc)

	be.Nonzero(t, err)
	be.Zero(t, msg)
	be.Equal(t, context.Canceled, err)
}

func TestDoSessionClosed(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	session, err := NewSession(tt)
	be.NilErr(t, err)

	// Close the transport to simulate connection loss
	_ = tt.Close()

	// Give recvLoop time to detect closure
	time.Sleep(50 * time.Millisecond)

	rpc := NewRPC("test-op")
	ctx := context.Background()
	msg, err := session.Do(ctx, rpc)

	be.Nonzero(t, err)
	be.Zero(t, msg)
}

func TestCallSuccess(t *testing.T) {
	tt := testutil.NewTransport(func(req string) []string {
		if strings.Contains(req, "<hello") {
			return []string{helloGood}
		}
		msgID := testutil.ExtractMessageID(req)
		return []string{testutil.Reply(msgID, `<data><result>success</result></data>`)}
	})

	session, err := NewSession(tt)
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()

	type TestReply struct {
		XMLName xml.Name `xml:"rpc-reply"`
		Data    struct {
			Result string `xml:"result"`
		} `xml:"data"`
	}

	var reply TestReply
	err = session.Call(context.Background(), "test-op", &reply)
	be.NilErr(t, err)
	be.Equal(t, "success", reply.Data.Result)
}

func TestCallWithRPCError(t *testing.T) {
	tt := testutil.NewTransport(func(req string) []string {
		if strings.Contains(req, "<hello") {
			return []string{helloGood}
		}
		msgID := testutil.ExtractMessageID(req)
		return []string{testutil.Reply(msgID, `<rpc-error>
			<error-type>application</error-type>
			<error-tag>operation-failed</error-tag>
			<error-severity>error</error-severity>
			<error-message>Test error</error-message>
		</rpc-error>`)}
	})

	session, err := NewSession(tt)
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()

	err = session.Call(context.Background(), "test-op", nil)
	be.Nonzero(t, err)

	var rpcErrors RPCErrors
	be.True(t, errors.As(err, &rpcErrors))
	be.Equal(t, 1, len(rpcErrors))
	be.Equal(t, ErrTypeApp, rpcErrors[0].Type)
	be.Equal(t, "Test error", rpcErrors[0].Message)
	be.NilErr(t, session.Err())
}

func TestCallWithRPCWarning(t *testing.T) {
	tt := testutil.NewTransport(func(req string) []string {
		if strings.Contains(req, "<hello") {
			return []string{helloGood}
		}
		msgID := testutil.ExtractMessageID(req)
		return []string{testutil.Reply(msgID, `<rpc-error>
			<error-type>application</error-type>
			<error-tag>operation-failed</error-tag>
			<error-severity>warning</error-severity>
			<error-message>Test warning</error-message>
		</rpc-error>
		<ok/>`)}
	})

	session, err := NewSession(tt)
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()

	err = session.Call(context.Background(), "test-op", nil)
	be.NilErr(t, err)
}

func TestCallNilReply(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	session, err := NewSession(tt)
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()

	// Should not panic with nil reply
	err = session.Call(context.Background(), "test-op", nil)
	be.NilErr(t, err)
}

func benchmarkSession(b *testing.B, payload []byte, chunked bool) *Session {
	b.Helper()
	client, server := net.Pipe()
	tr := &pipeTransport{Framer: transport.NewFramer(client, client), Conn: client}
	peer := transport.NewFramer(server, server)
	if chunked {
		tr.Upgrade()
		peer.Upgrade()
	}
	s := newSession(tr, WithLogger(nil))
	go s.sendLoop()
	recvDone := make(chan struct{})
	go func() {
		defer close(recvDone)
		s.recvLoop()
	}()
	peerDone := make(chan struct{})
	go func() {
		defer close(peerDone)
		defer func() { _ = server.Close() }()
		for {
			r, err := peer.MsgReader()
			if err != nil {
				return
			}
			_, err = io.Copy(io.Discard, r)
			closeErr := r.Close()
			if err != nil || closeErr != nil {
				return
			}
			w, err := peer.MsgWriter()
			if err != nil {
				return
			}
			_, err = w.Write(payload)
			closeErr = w.Close()
			if err != nil || closeErr != nil {
				return
			}
		}
	}()
	b.Cleanup(func() {
		_ = client.Close()
		_ = server.Close()
		<-peerDone
		<-recvDone
		<-s.sendDone
	})
	return s
}

func BenchmarkCall(b *testing.B) {
	for _, chunked := range []bool{false, true} {
		for _, decode := range []bool{false, true} {
			for _, size := range []int{200, 128 * 1024} {
				b.Run(fmt.Sprintf("chunked=%t/decode=%t/bytes=%d", chunked, decode, size), func(b *testing.B) {
					payload := []byte(testutil.Reply("1", "<data>"+strings.Repeat("x", size)+"</data>"))
					s := benchmarkSession(b, payload, chunked)
					var response struct {
						Data string `xml:"data"`
					}
					var reply any
					if decode {
						reply = &response
					}
					op := "<get/>"
					b.ReportAllocs()
					b.SetBytes(int64(len(payload)))
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						// Keep the reply bytes fixed across iterations.
						s.seq.Store(0)
						if err := s.Call(b.Context(), op, reply); err != nil {
							b.Fatal(err)
						}
						if decode && len(response.Data) != size {
							b.Fatalf("decoded %d bytes, want %d", len(response.Data), size)
						}
					}
				})
			}
		}
	}
}

func BenchmarkDo(b *testing.B) {
	for _, chunked := range []bool{false, true} {
		for _, decode := range []bool{false, true} {
			for _, size := range []int{200, 128 * 1024} {
				b.Run(fmt.Sprintf("chunked=%t/decode=%t/bytes=%d", chunked, decode, size), func(b *testing.B) {
					payload := []byte(testutil.Reply("1", "<data>"+strings.Repeat("x", size)+"</data>"))
					s := benchmarkSession(b, payload, chunked)
					var response struct {
						Data string `xml:"data"`
					}
					rpc := NewRPC("<get/>")
					b.ReportAllocs()
					b.SetBytes(int64(len(payload)))
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						s.seq.Store(0)
						msg, err := s.Do(b.Context(), rpc)
						if err != nil {
							b.Fatal(err)
						}
						if decode {
							if err := msg.Decode(&response); err != nil {
								b.Fatal(err)
							}
							if len(response.Data) != size {
								b.Fatalf("decoded %d bytes, want %d", len(response.Data), size)
							}
						} else {
							n, err := io.Copy(io.Discard, msg)
							closeErr := msg.Close()
							if err != nil || closeErr != nil || n != int64(len(payload)) {
								b.Fatalf("Read = %d, %v; Close = %v", n, err, closeErr)
							}
						}
					}
				})
			}
		}
	}
}

func BenchmarkInterfaces(b *testing.B) {
	for _, chunked := range []bool{false, true} {
		for _, decode := range []bool{false, true} {
			for _, count := range []int{1, 256} {
				b.Run(fmt.Sprintf("chunked=%t/decode=%t/interfaces=%d", chunked, decode, count), func(b *testing.B) {
					var body strings.Builder
					body.WriteString(`<data><interfaces xmlns="urn:ietf:params:xml:ns:yang:ietf-interfaces">`)
					for i := range count {
						fmt.Fprintf(&body, `<interface>
<name>eth%d</name><description>Uplink &amp; transit</description>
<type xmlns:ianaift="urn:ietf:params:xml:ns:yang:iana-if-type">ianaift:ethernetCsmacd</type>
<enabled>true</enabled><oper-status>up</oper-status>
<ipv4 xmlns="urn:ietf:params:xml:ns:yang:ietf-ip"><mtu>1500</mtu>
<address><ip>192.0.2.1</ip><prefix-length>24</prefix-length></address></ipv4>
<statistics><in-octets>123456789</in-octets><out-octets>987654321</out-octets></statistics>
</interface>`, i)
					}
					body.WriteString(`</interfaces></data>`)
					payload := []byte(testutil.Reply("1", body.String()))
					type interfaceReply struct {
						Interfaces []struct {
							Name        string `xml:"name"`
							Description string `xml:"description"`
							Type        string `xml:"type"`
							Enabled     bool   `xml:"enabled"`
							OperStatus  string `xml:"oper-status"`
							IPv4        struct {
								MTU       int `xml:"mtu"`
								Addresses []struct {
									IP           string `xml:"ip"`
									PrefixLength int    `xml:"prefix-length"`
								} `xml:"address"`
							} `xml:"ipv4"`
							Statistics struct {
								InOctets  uint64 `xml:"in-octets"`
								OutOctets uint64 `xml:"out-octets"`
							} `xml:"statistics"`
						} `xml:"data>interfaces>interface"`
					}
					check := func(b *testing.B, response *interfaceReply) {
						b.Helper()
						if !decode {
							return
						}
						be.Equal(b, count, len(response.Interfaces))
						for i, iface := range response.Interfaces {
							be.Equal(b, fmt.Sprintf("eth%d", i), iface.Name)
							be.Equal(b, "Uplink & transit", iface.Description)
							be.Equal(b, "ianaift:ethernetCsmacd", iface.Type)
							be.True(b, iface.Enabled)
							be.Equal(b, "up", iface.OperStatus)
							be.Equal(b, 1500, iface.IPv4.MTU)
							be.Equal(b, 1, len(iface.IPv4.Addresses))
							be.Equal(b, "192.0.2.1", iface.IPv4.Addresses[0].IP)
							be.Equal(b, 24, iface.IPv4.Addresses[0].PrefixLength)
							be.Equal(b, uint64(123456789), iface.Statistics.InOctets)
							be.Equal(b, uint64(987654321), iface.Statistics.OutOctets)
						}
					}
					b.Run("Call", func(b *testing.B) {
						s := benchmarkSession(b, payload, chunked)
						var response interfaceReply
						var reply any
						if decode {
							reply = &response
						}
						b.ReportAllocs()
						b.SetBytes(int64(len(payload)))
						b.ResetTimer()
						for i := 0; i < b.N; i++ {
							s.seq.Store(0)
							response.Interfaces = nil
							if err := s.Call(b.Context(), "<get/>", reply); err != nil {
								b.Fatal(err)
							}
						}
						b.StopTimer()
						check(b, &response)
					})
					b.Run("Do", func(b *testing.B) {
						s := benchmarkSession(b, payload, chunked)
						var response interfaceReply
						rpc := NewRPC("<get/>")
						b.ReportAllocs()
						b.SetBytes(int64(len(payload)))
						b.ResetTimer()
						for i := 0; i < b.N; i++ {
							s.seq.Store(0)
							response.Interfaces = nil
							msg, err := s.Do(b.Context(), rpc)
							if err != nil {
								b.Fatal(err)
							}
							if decode {
								if err := msg.Decode(&response); err != nil {
									b.Fatal(err)
								}
							} else {
								n, err := io.Copy(io.Discard, msg)
								closeErr := msg.Close()
								if err != nil || closeErr != nil || n != int64(len(payload)) {
									b.Fatalf("Read = %d, %v; Close = %v", n, err, closeErr)
								}
							}
						}
						b.StopTimer()
						check(b, &response)
					})
				})
			}
		}
	}
}

func TestCancelAfterCallKeepsSessionOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tr := testutil.NewTransport(echoHandler)
		defer func() { _ = tr.Close() }()
		s, err := NewSession(tr, WithLogger(nil))
		be.NilErr(t, err)

		ctx, cancel := context.WithCancel(t.Context())
		err = s.Call(ctx, RawXML("<get/>"), nil)
		cancel()
		be.NilErr(t, err)
		synctest.Wait()
		be.NilErr(t, s.Call(t.Context(), RawXML("<get/>"), nil))
	})
}

func TestCallContextCanceled(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	session, err := NewSession(tt)
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = session.Call(ctx, "test-op", nil)
	be.Nonzero(t, err)
	be.Equal(t, context.Canceled, err)
}

// framedInputTransport exercises the actual message framing without a network
// handshake or the whole-message reads supplied by testutil.Transport.
type framedInputTransport struct {
	*transport.Framer
}

func (*framedInputTransport) Close() error { return nil }

func frameMessage(payload string, chunkSize int) []byte {
	if chunkSize == 0 {
		return []byte(payload + "]]>]]>")
	}
	var wire bytes.Buffer
	for len(payload) > 0 {
		n := min(chunkSize, len(payload))
		fmt.Fprintf(&wire, "\n#%d\n%s", n, payload[:n])
		payload = payload[n:]
	}
	wire.WriteString("\n##\n")
	return wire.Bytes()
}

func TestRecvMsgFragmentedEnvelope(t *testing.T) {
	for _, notification := range []bool{false, true} {
		for _, padding := range []int{0, 8192} {
			for _, chunkSize := range []int{0, 1, 4, 64, 16384} {
				t.Run(fmt.Sprintf("notification=%t/padding=%d/chunk=%d", notification, padding, chunkSize), func(t *testing.T) {
					// Include a long attribute and prologue, and verify exact replay of
					// all bytes read while locating the envelope (including read-ahead).
					payload := `<?xml version="1.0"?><!--prefix-->` + testutil.OKReply("42")
					if notification {
						payload = `<notification xmlns="` + NotificationNamespace + `"><eventTime>2026-01-01T00:00:00Z</eventTime></notification>`
					}
					payload = strings.Replace(payload, `xmlns=`, `extra="`+strings.Repeat("x", padding)+`" xmlns=`, 1)
					tr := &framedInputTransport{transport.NewFramer(bytes.NewReader(frameMessage(payload, chunkSize)), io.Discard)}
					if chunkSize > 0 {
						tr.Upgrade()
					}
					messages := make(chan *Message, 1)
					ctx, cancel := context.WithTimeout(t.Context(), time.Second)
					defer cancel()
					s := newSession(tr, WithLogger(nil), WithNotifHandlerFunc(func(_ context.Context, msg *Message) {
						messages <- msg
						<-ctx.Done() // Keep the handler from closing before the test reads.
					}))
					defer s.notifCancel()
					s.reqs["42"] = &pendingResp{msg: messages, done: make(chan struct{})}
					done := make(chan error, 1)
					go func() { done <- s.recvMsg(make([]byte, 4096)) }()
					select {
					case msg := <-messages:
						got, err := io.ReadAll(msg)
						closeErr := msg.Close()
						be.NilErr(t, err)
						be.NilErr(t, closeErr)
						be.Equal(t, payload, string(got))
						be.NilErr(t, <-done)
					case err := <-done:
						t.Fatalf("dispatch failed: %v", err)
					case <-ctx.Done():
						t.Fatal(ctx.Err())
					}
				})
			}
		}
	}
}

func BenchmarkRecvMsg(b *testing.B) {
	for _, chunkSize := range []int{0, 4096} {
		for _, size := range []int{200, 128 * 1024} {
			b.Run(fmt.Sprintf("chunk=%d/bytes=%d", chunkSize, size), func(b *testing.B) {
				payload := `<notification xmlns="` + NotificationNamespace + `"><data>` + strings.Repeat("x", size) + `</data></notification>`
				wire := frameMessage(payload, chunkSize)
				src := bytes.NewReader(wire)
				tr := &framedInputTransport{transport.NewFramer(src, io.Discard)}
				if chunkSize > 0 {
					tr.Upgrade()
				}
				var readErr error
				var n int64
				s := newSession(tr, WithLogger(nil), WithNotifHandlerFunc(func(_ context.Context, msg *Message) {
					// recvMsg waits for Close, synchronizing these results.
					n, readErr = io.Copy(io.Discard, msg)
				}))
				defer s.notifCancel()
				buf := make([]byte, 4096)
				b.ReportAllocs()
				b.SetBytes(int64(len(payload)))
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					src.Reset(wire)
					if err := s.recvMsg(buf); err != nil {
						b.Fatal(err)
					}
					if readErr != nil || n != int64(len(payload)) {
						b.Fatalf("Read = %d, %v", n, readErr)
					}
				}
			})
		}
	}
}

func BenchmarkSessionReader(b *testing.B) {
	for _, bm := range []struct {
		name       string
		bodySize   int
		attrSize   int
		fragmented bool
	}{
		{name: "Small", bodySize: 200},
		{name: "Large", bodySize: 128 * 1024},
		{name: "Fragmented", bodySize: 200, fragmented: true},
		{name: "LargeEnvelope", bodySize: 200, attrSize: 8192},
	} {
		b.Run(bm.name, func(b *testing.B) {
			payload := testutil.Reply("42", "<data>"+strings.Repeat("x", bm.bodySize)+"</data>")
			if bm.attrSize > 0 {
				payload = strings.Replace(payload, `message-id=`, `extra="`+strings.Repeat("x", bm.attrSize)+`" message-id=`, 1)
			}
			src := strings.NewReader(payload)
			var r io.Reader = src
			if bm.fragmented {
				r = iotest.OneByteReader(src)
			}
			buf := make([]byte, 4096)
			b.ReportAllocs()
			b.SetBytes(int64(len(payload)))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				src.Reset(payload)
				reader := &sessionReader{r: r, buf: buf[:0]}
				start, err := reader.readEnvelope()
				if err != nil {
					b.Fatal(err)
				}
				if start.Name.Local != "rpc-reply" || getMessageID(start.Attr) != "42" {
					b.Fatalf("unexpected envelope: %+v", start)
				}
				n, err := io.Copy(io.Discard, reader)
				if err != nil || n != int64(len(payload)) {
					b.Fatalf("Read = %d, %v; want %d bytes", n, err, len(payload))
				}
			}
		})
	}
}

func TestSessionReader(t *testing.T) {
	for _, size := range []int{0, 1, 4096} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			payload := []byte(strings.Repeat("<data>payload</data>", 1000))
			r := &sessionReader{
				r:   iotest.DataErrReader(bytes.NewReader(payload)),
				buf: make([]byte, 0, size),
			}
			be.NilErr(t, iotest.TestReader(r, payload))
			be.AllEqual(t, payload, r.buf)
		})
	}
	wantErr := errors.New("read failed")
	r := &sessionReader{r: iotest.ErrReader(wantErr)}
	_, err := r.ReadByte()
	be.True(t, errors.Is(err, wantErr))
	r = &sessionReader{r: emptyReader{}}
	_, err = r.ReadByte()
	be.True(t, errors.Is(err, io.ErrNoProgress))
}

func TestSessionReaderReplay(t *testing.T) {
	payload := testutil.Reply("42", "<data>"+strings.Repeat("x", 128*1024)+"</data>")
	for _, size := range []int{0, 1, 4096} {
		for _, method := range []string{"Read", "ReadByte", "mixed"} {
			t.Run(fmt.Sprintf("buffer=%d/%s", size, method), func(t *testing.T) {
				r := &sessionReader{
					r:   iotest.DataErrReader(strings.NewReader(payload)),
					buf: make([]byte, 0, size),
				}
				start, err := r.readEnvelope()
				be.NilErr(t, err)
				be.Equal(t, "rpc-reply", start.Name.Local)
				be.Equal(t, "42", getMessageID(start.Attr))
				capacity := cap(r.buf)

				switch method {
				case "Read":
					be.NilErr(t, iotest.TestReader(r, []byte(payload)))
				case "ReadByte":
					var got []byte
					for {
						b, err := r.ReadByte()
						if err != nil {
							be.True(t, errors.Is(err, io.EOF))
							break
						}
						got = append(got, b)
					}
					be.Equal(t, payload, string(got))
				case "mixed":
					got := make([]byte, capacity+17)
					_, err := io.ReadFull(r, got)
					be.NilErr(t, err)
					b, err := r.ReadByte()
					be.NilErr(t, err)
					got = append(got, b)
					rest, err := io.ReadAll(r)
					be.NilErr(t, err)
					be.Equal(t, payload, string(append(got, rest...)))
				}
				be.Equal(t, capacity, cap(r.buf))
				_, err = r.ReadByte()
				be.True(t, errors.Is(err, io.EOF))
			})
		}
	}
}

func TestSessionReaderEnvelopeSize(t *testing.T) {
	const limit = 64 << 10
	const tag = "<rpc-reply>"
	for _, size := range []int{0, 1, 4096, 5000, limit + 1} {
		for _, over := range []int{0, 1} {
			t.Run(fmt.Sprintf("buffer=%d/over=%d", size, over), func(t *testing.T) {
				payload := strings.Repeat(" ", limit-len(tag)+over) + tag + strings.Repeat("x", limit)
				src := strings.NewReader(payload)
				r := &sessionReader{r: src, buf: make([]byte, 0, size)}
				_, err := r.readEnvelope()
				be.Equal(t, over > 0, errors.Is(err, ErrMessageTooLarge))
				if over == 0 {
					be.NilErr(t, err)
				}
				be.Equal(t, limit, len(payload)-src.Len())
			})
		}
	}
}

func TestSessionReaderBodyError(t *testing.T) {
	wantErr := errors.New("connection interrupted")
	payload := testutil.Reply("42", "<data>"+strings.Repeat("x", 8192)+"</data>")
	r := &sessionReader{
		r:   iotest.DataErrReader(io.MultiReader(strings.NewReader(payload), iotest.ErrReader(wantErr))),
		buf: make([]byte, 0, 4096),
	}
	_, err := r.readEnvelope()
	be.NilErr(t, err)
	got, err := io.ReadAll(r)
	be.Equal(t, payload, string(got))
	be.True(t, errors.Is(err, wantErr))
	_, err = r.Read(make([]byte, 1))
	be.True(t, errors.Is(err, wantErr))
	_, err = r.ReadByte()
	be.True(t, errors.Is(err, wantErr))
}

type emptyReader struct{}

func (emptyReader) Read([]byte) (int, error) { return 0, nil }

type readerOverrideTransport struct {
	*framedInputTransport
	reader io.Reader
}

func (tr readerOverrideTransport) MsgReader() (io.ReadCloser, error) {
	return io.NopCloser(tr.reader), nil
}

func TestRecvMsgPreservesReadError(t *testing.T) {
	wantErr := errors.New("connection interrupted")
	payload := `<notification xmlns="` + NotificationNamespace + `"><data>payload</data></notification>`
	tr := readerOverrideTransport{
		framedInputTransport: &framedInputTransport{transport.NewFramer(nil, io.Discard)},
		// Deliver a complete envelope and a read error in the same Read call.
		reader: iotest.DataErrReader(io.MultiReader(strings.NewReader(payload), iotest.ErrReader(wantErr))),
	}
	var got []byte
	var readErr error
	s := newSession(tr, WithLogger(nil), WithNotifHandlerFunc(func(_ context.Context, msg *Message) {
		got, readErr = io.ReadAll(msg)
	}))
	defer s.notifCancel()
	be.True(t, errors.Is(s.recvMsg(make([]byte, 4096)), wantErr))
	be.Equal(t, payload, string(got))
	be.True(t, errors.Is(readErr, wantErr))
}

type resetOnceReader struct{ err error }

func (r *resetOnceReader) Read([]byte) (int, error) {
	err := r.err
	r.err = io.EOF
	return 0, err
}

func TestSessionErrReplyFailure(t *testing.T) {
	for _, read := range []bool{false, true} {
		t.Run(fmt.Sprintf("read=%t", read), func(t *testing.T) {
			// Fail after the envelope, either during Read or the Close drain.
			payload := testutil.Reply("42", strings.Repeat("x", 8192))
			src := io.MultiReader(strings.NewReader(payload), &resetOnceReader{err: syscall.ECONNRESET})
			tr := &framedInputTransport{transport.NewFramer(src, io.Discard)}
			s := newSession(tr, WithLogger(nil))
			req := &pendingResp{msg: make(chan *Message), done: make(chan struct{})}
			s.reqs["42"] = req
			go s.recvLoop()
			msg := <-req.msg
			if read {
				_, err := io.ReadAll(msg)
				be.True(t, errors.Is(err, syscall.ECONNRESET))
			}
			_ = msg.Close()
			<-s.Done()
			be.True(t, errors.Is(s.Err(), syscall.ECONNRESET))
		})
	}
}

func TestMessageCloseBeforeCancelCallback(t *testing.T) {
	s := newSession(&framedInputTransport{}, WithLogger(nil))
	ctx, cancel := context.WithCancel(t.Context())
	r := &msgReader{
		session: s, closer: &testCloser{}, done: make(chan struct{}),
		ctx: ctx, stop: func() bool { return false },
	}
	// Model a blocked Read and a cancellation whose callback hasn't run yet.
	r.mu.Lock()
	cancel()
	go func() { _ = r.Close() }()
	<-s.trDone
	r.mu.Unlock()
	<-r.done
	be.Equal(t, context.Canceled, r.closeErr)
	be.Equal(t, context.Canceled, s.Err())
}

func TestRecvMsgMissingMessageID(t *testing.T) {
	tt := testutil.NewTransport(func(req string) []string {
		if strings.Contains(req, "<hello") {
			return []string{helloGood}
		}
		id := testutil.ExtractMessageID(req)
		// Neither of the first two replies has a NETCONF message-id.
		return []string{
			`<rpc-reply xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><data>missing</data></rpc-reply>`,
			`<rpc-reply xmlns="urn:ietf:params:xml:ns:netconf:base:1.0" xmlns:x="urn:example" x:message-id="` + id + `"><data>extension</data></rpc-reply>`,
			testutil.Reply(id, "<data>valid</data>"),
		}
	})
	s, err := NewSession(tt)
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	var reply struct {
		Data string `xml:"data"`
	}
	be.NilErr(t, s.Call(ctx, "get", &reply))
	be.Equal(t, "valid", reply.Data)
}

func TestRecvMsgUnexpectedReply(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	_, err := NewSession(tt)
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()

	// Push reply with message-id that doesn't match any pending request
	tt.Push(`<rpc-reply xmlns="urn:ietf:params:xml:ns:netconf:base:1.0" message-id="999"><ok/></rpc-reply>`)

	// Give recvLoop time to process
	time.Sleep(50 * time.Millisecond)
}

func TestDoShutdownAfterWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newSession(testutil.NewTransport(nil), WithLogger(nil))
		defer s.notifCancel()
		done := make(chan error, 1)
		go func() {
			_, err := s.Do(context.Background(), NewRPC("test-op"))
			done <- err
		}()
		(<-s.outQ).done <- nil
		synctest.Wait()

		// A caller waiting for a reply must observe shutdown directly, even
		// if the receive loop cannot make progress.
		s.shutdown(ErrClosed)
		be.Equal(t, ErrClosed, <-done)
		be.Zero(t, len(s.reqs))
	})
}

func TestRecvMsgUnknownMessageType(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	_, err := NewSession(tt)
	be.NilErr(t, err)

	// Push unknown message type
	tt.Push(`<unknown-message xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"/>`)

	// Give recvLoop time to process and exit
	time.Sleep(100 * time.Millisecond)

	// Transport should be closed
	be.True(t, tt.Closed())
}

func TestReceiveShutdownLogging(t *testing.T) {
	for _, version := range []string{"1.0", "1.1"} {
		for _, closing := range []bool{false, true} {
			name := "unexpected disconnect"
			if closing {
				name = "session shutdown"
			}
			t.Run(version+"/"+name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					input, peer := io.Pipe()
					defer func() { _ = input.Close() }()
					defer func() { _ = peer.Close() }()
					tr := struct {
						*transport.Framer
						io.Closer
					}{transport.NewFramer(input, io.Discard), input}
					if version == "1.1" {
						tr.Upgrade()
					}
					var logs bytes.Buffer
					s := newSession(tr, WithLogger(slog.New(slog.NewTextHandler(&logs, nil))))
					defer s.notifCancel()
					go s.recvLoop()
					// Wait until the receiver is blocked waiting for the next frame.
					synctest.Wait()
					if closing {
						s.shutdown(ErrClosed)
					}
					be.NilErr(t, peer.Close())
					synctest.Wait()

					if closing {
						be.Equal(t, "", logs.String())
					} else {
						be.True(t, strings.Contains(logs.String(), "failed to close message reader"))
						be.True(t, strings.Contains(logs.String(), "unexpected EOF"))
						be.True(t, strings.Contains(logs.String(), "connection closed unexpectedly"))
					}
				})
			})
		}
	}
}

func TestCloseSuccess(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	session, err := NewSession(tt)
	be.NilErr(t, err)
	be.NilErr(t, session.Err())

	err = session.Close(context.Background())
	be.NilErr(t, err)
	be.Equal(t, ErrClosed, session.Err())
	be.True(t, tt.Closed())

	requests := tt.Outputs()
	be.Equal(t, 2, len(requests))
	var req struct {
		XMLName   xml.Name `xml:"urn:ietf:params:xml:ns:netconf:base:1.0 rpc"`
		Operation xml.Name `xml:",any"`
	}
	be.NilErr(t, xml.Unmarshal([]byte(requests[1]), &req))
	be.Equal(t, xml.Name{Space: req.XMLName.Space, Local: "close-session"}, req.Operation)
}

func TestSessionErrPeerClosesAfterReply(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, server := net.Pipe()
		s := newSession(&pipeTransport{transport.NewFramer(client, client), client}, WithLogger(nil))
		go s.sendLoop()
		go s.recvLoop()
		go func() {
			defer func() { _ = server.Close() }()
			peer := transport.NewFramer(server, server)
			req, err := peer.MsgReader()
			be.NilErr(t, err)
			be.NilErr(t, req.Close())
			_, err = io.WriteString(server, testutil.OKReply("1")+"]]>]]>")
			be.NilErr(t, err)
		}()
		be.NilErr(t, s.Close(t.Context()))
		synctest.Wait()
		be.Equal(t, ErrClosed, s.Err())
	})
}

func TestCloseRPCError(t *testing.T) {
	tr := testutil.NewTransport(func(req string) []string {
		if strings.Contains(req, "<hello") {
			return []string{helloGood}
		}
		return []string{testutil.Reply(testutil.ExtractMessageID(req), `<rpc-error>
			<error-type>protocol</error-type>
			<error-tag>operation-failed</error-tag>
			<error-severity>error</error-severity>
			<error-message>Close rejected</error-message>
		</rpc-error>`)}
	})
	cleanupErr := errors.New("transport cleanup failed")
	session, err := NewSession(&errorTransport{Transport: tr, closeErr: cleanupErr})
	be.NilErr(t, err)

	err = session.Close(context.Background())
	var rpcErrors RPCErrors
	be.True(t, errors.As(err, &rpcErrors))
	be.Equal(t, 1, len(rpcErrors))
	be.Equal(t, "Close rejected", rpcErrors[0].Message)
	be.True(t, errors.Is(err, cleanupErr))
	be.True(t, tr.Closed())
}

func TestCloseInvalidReply(t *testing.T) {
	tr := testutil.NewTransport(func(req string) []string {
		if strings.Contains(req, "<hello") {
			return []string{helloGood}
		}
		return []string{testutil.Reply(testutil.ExtractMessageID(req), "<ok>")}
	})
	session, err := NewSession(tr)
	be.NilErr(t, err)

	err = session.Close(context.Background())
	var syntaxErr *xml.SyntaxError
	be.True(t, errors.As(err, &syntaxErr))
	be.True(t, tr.Closed())
}

func TestCloseSilentPeer(t *testing.T) {
	for _, tc := range []struct {
		name          string
		timeout, want time.Duration
	}{
		{name: "no deadline", want: 30 * time.Second},
		{name: "longer deadline", timeout: time.Minute, want: time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				tr := testutil.NewTransport(func(req string) []string {
					if strings.Contains(req, "<hello") {
						return []string{helloGood}
					}
					return nil
				})
				s, err := NewSession(tr, WithLogger(nil))
				be.NilErr(t, err)

				ctx := context.Background()
				if tc.timeout > 0 {
					var cancel context.CancelFunc
					ctx, cancel = context.WithTimeout(ctx, tc.timeout)
					defer cancel()
				}
				start := time.Now()
				err = s.Close(ctx)
				be.True(t, errors.Is(err, context.DeadlineExceeded))
				be.Equal(t, tc.want, time.Since(start))
			})
		})
	}
}

func TestCloseAfterDisconnect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tr := testutil.NewTransport(echoHandler)
		session, err := NewSession(tr)
		be.NilErr(t, err)
		be.NilErr(t, tr.Close())
		synctest.Wait()

		be.True(t, errors.Is(session.Err(), io.ErrUnexpectedEOF))
		be.Equal(t, ErrClosed, session.Close(context.Background()))
		be.True(t, errors.Is(session.Err(), io.ErrUnexpectedEOF))
	})
}

func TestSessionErrPublishedBeforeDone(t *testing.T) {
	tr := readerOverrideTransport{
		framedInputTransport: &framedInputTransport{transport.NewFramer(nil, io.Discard)},
		reader:               iotest.ErrReader(syscall.ECONNRESET),
	}
	s := newSession(tr, WithLogger(nil))
	go s.recvLoop()
	<-s.Done()
	cause := s.Err()
	be.True(t, errors.Is(cause, syscall.ECONNRESET))
	s.shutdown(ErrClosed)
	be.Equal(t, cause, s.Err())
}

func TestReceiveFailureStopsSession(t *testing.T) {
	for _, failure := range []string{"disconnect", "invalid envelope"} {
		t.Run(failure, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				tr := testutil.NewTransport(nil)
				notifDone := make(chan struct{})
				session := newSession(tr, WithLogger(nil), WithNotifHandlerFunc(func(ctx context.Context, msg *Message) {
					be.NilErr(t, msg.Close())
					<-ctx.Done()
					close(notifDone)
				}))
				defer func() { _ = session.Close(context.Background()) }()
				go session.sendLoop()
				go session.recvLoop()
				tr.Push(`<notification xmlns="` + NotificationNamespace + `"/>`)

				pending := make(chan error, 1)
				go func() {
					_, err := session.Do(context.Background(), NewRPC("test-op"))
					pending <- err
				}()
				synctest.Wait()
				if failure == "disconnect" {
					be.NilErr(t, tr.Close())
				} else {
					tr.Push(`<invalid/>`)
				}
				synctest.Wait()

				be.Equal(t, ErrClosed, <-pending)
				if failure == "disconnect" {
					be.True(t, errors.Is(session.Err(), io.ErrUnexpectedEOF))
				} else {
					be.In(t, "unknown message type: invalid", session.Err().Error())
				}
				be.Equal(t, context.Canceled, session.notifCtx.Err())
				select {
				case <-notifDone:
				default:
					t.Error("notification handler was not canceled")
				}
				select {
				case <-session.sendDone:
				default:
					t.Error("send loop did not stop")
				}
				msg, err := session.Do(context.Background(), NewRPC("after-disconnect"))
				be.Zero(t, msg)
				be.Equal(t, ErrClosed, err)
			})
		})
	}
}

func TestReceiveFailureUnblocksSenders(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		tr := testutil.NewTransport(func(string) []string {
			<-release
			return nil
		})
		session := newSession(tr, WithLogger(nil))
		defer func() {
			close(release)
			_ = session.Close(context.Background())
		}()
		go session.sendLoop()
		go session.recvLoop()

		done := make(chan error, 2)
		for range 2 {
			go func() {
				_, err := session.Do(context.Background(), NewRPC("test-op"))
				done <- err
			}()
		}
		synctest.Wait()
		be.NilErr(t, tr.Close())
		synctest.Wait()

		for range 2 {
			select {
			case err := <-done:
				be.Equal(t, ErrClosed, err)
			default:
				t.Fatal("request remained blocked after receive failure")
			}
		}
	})
}

type pipeTransport struct {
	*transport.Framer
	net.Conn
}

func TestCallReplySize(t *testing.T) {
	body := "<data>" + strings.Repeat("x", 10_000) + "</data>"
	size := int64(len(testutil.Reply("1", body)))
	for _, tc := range []struct {
		name    string
		limit   int64
		wantErr error
	}{
		{"exact", size, nil},
		{"over", size - 1, ErrMessageTooLarge},
		{"unlimited", 0, nil},
		{"negative", -1, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tr := testutil.NewTransport(func(req string) []string {
				if strings.Contains(req, "<hello") {
					return []string{helloGood}
				}
				return []string{testutil.Reply(testutil.ExtractMessageID(req), body)}
			})
			defer func() { _ = tr.Close() }()
			s, err := NewSession(tr, WithLogger(nil), WithMaxReplySize(tc.limit))
			be.NilErr(t, err)

			// The limit applies whether or not the reply is decoded.
			err = s.Call(t.Context(), RawXML("<get/>"), nil)
			be.True(t, errors.Is(err, tc.wantErr))
			if tc.wantErr != nil {
				<-s.Done()
				be.True(t, errors.Is(s.Err(), ErrMessageTooLarge))
				return
			}
			var reply struct {
				Data string `xml:"data"`
			}
			be.NilErr(t, s.Call(t.Context(), RawXML("<get/>"), &reply))
			be.Equal(t, 10_000, len(reply.Data))
		})
	}
}

// Call must reject a reply as soon as it is over the limit, even if the peer
// then stops sending without ending the message.
func TestCallReplySizeStalled(t *testing.T) {
	const start = `<rpc-reply xmlns="urn:ietf:params:xml:ns:netconf:base:1.0" message-id="1">`
	for _, tc := range []struct {
		name  string
		limit int
		sent  string
	}{
		{"in body", len(start) + 10, start + "<data>12345"},
		{"after start tag", len(start) - 1, start},
		{"in start tag", 10, start},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client, server := net.Pipe()
				defer func() { _ = server.Close() }()
				go func() {
					peer := transport.NewFramer(server, server)
					hello := strings.ReplaceAll(helloGood, "base:1.1", "base:1.0")
					for _, out := range []string{hello + "]]>]]>", tc.sent} {
						r, err := peer.MsgReader()
						if err != nil {
							return
						}
						_ = r.Close()
						_, _ = io.WriteString(server, out)
					}
				}()

				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
				defer cancel()
				tr := &pipeTransport{transport.NewFramer(client, client), client}
				s, err := NewSessionContext(ctx, tr, WithLogger(nil), WithMaxReplySize(int64(tc.limit)))
				be.NilErr(t, err)
				err = s.Call(ctx, RawXML("<get/>"), nil)
				be.True(t, errors.Is(err, ErrMessageTooLarge))
				<-s.Done()
			})
		})
	}
}

func TestDoIgnoresReplySize(t *testing.T) {
	tr := testutil.NewTransport(echoHandler)
	defer func() { _ = tr.Close() }()
	s, err := NewSession(tr, WithLogger(nil), WithMaxReplySize(1))
	be.NilErr(t, err)
	msg, err := s.Do(t.Context(), NewRPC(RawXML("<get/>")))
	be.NilErr(t, err)
	be.NilErr(t, msg.Decode(&RPCReply{}))
}

// A peer that never stops sending must be cut off, not drained.
func TestEndlessMessage(t *testing.T) {
	const reply = `<rpc-reply xmlns="urn:ietf:params:xml:ns:netconf:base:1.0" message-id="1"><data>`
	for _, stage := range []string{
		"hello", "malformed hello", "after hello",
		"envelope", "malformed envelope", "unknown message",
		"reply", "after reply",
	} {
		t.Run(stage, func(t *testing.T) {
			client, server := net.Pipe()
			defer func() { _ = client.Close() }()
			go func() {
				peer := transport.NewFramer(server, server)
				start := map[string]string{
					"hello":              strings.TrimSuffix(helloGood, "</hello>"),
					"malformed hello":    "<>",
					"after hello":        helloGood,
					"envelope":           "<!--",
					"malformed envelope": "<>",
					"unknown message":    "<unknown>",
					"reply":              reply,
					"after reply":        reply + "</data></rpc-reply>",
				}[stage]
				r, err := peer.MsgReader()
				if err != nil {
					return
				}
				_ = r.Close()
				if !strings.Contains(stage, "hello") {
					hello := strings.ReplaceAll(helloGood, "base:1.1", "base:1.0")
					_, _ = io.WriteString(server, hello+"]]>]]>")
					if r, err = peer.MsgReader(); err != nil {
						return
					}
					_ = r.Close()
				}
				_, err = io.WriteString(server, start)
				for fill := strings.Repeat(" ", 32<<10); err == nil; {
					_, err = io.WriteString(server, fill)
				}
			}()

			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			tr := &pipeTransport{transport.NewFramer(client, client), client}
			s, err := NewSessionContext(ctx, tr, WithLogger(nil), WithMaxReplySize(1<<20))
			if strings.Contains(stage, "hello") {
				be.True(t, errors.Is(err, ErrMessageTooLarge))
				return
			}
			be.NilErr(t, err)
			err = s.Call(ctx, RawXML("<get/>"), &RPCReply{})
			if strings.Contains(stage, "reply") {
				be.True(t, errors.Is(err, ErrMessageTooLarge))
			} else {
				// The message can't be matched to a request.
				be.True(t, errors.Is(err, ErrClosed))
			}
			<-s.Done()
		})
	}
}

func TestCallErrorLeavesReply(t *testing.T) {
	// Errors count wherever they appear, and suppress decoding.
	const rpcErr = "<rpc-error><error-severity>error</error-severity></rpc-error>"
	for _, body := range []string{rpcErr + "<data>new</data>", "<data>new</data>" + rpcErr} {
		tr := testutil.NewTransport(func(req string) []string {
			if strings.Contains(req, "<hello") {
				return []string{helloGood}
			}
			return []string{testutil.Reply(testutil.ExtractMessageID(req), body)}
		})
		s, err := NewSession(tr, WithLogger(nil))
		be.NilErr(t, err)
		reply := struct {
			Data string `xml:"data"`
		}{"old"}
		err = s.Call(t.Context(), RawXML("<get/>"), &reply)
		_, ok := errors.AsType[RPCErrors](err)
		be.True(t, ok)
		be.Equal(t, "old", reply.Data)
		be.NilErr(t, tr.Close())
	}
}

func TestChunkBuffer(t *testing.T) {
	want := make([]byte, 5<<20)
	for i := range want {
		want[i] = byte(i ^ i>>8 ^ i>>16)
	}
	var b chunkBuffer
	for p := want; len(p) > 0; {
		n := min(len(p), 7001)
		_, err := b.Write(p[:n])
		be.NilErr(t, err)
		p = p[n:]
	}
	be.NilErr(t, iotest.TestReader(&b, want))
}

func TestClosePartialReplyDeadline(t *testing.T) {
	testPartialReplyDeadline(t, (*Session).Close)
}

func TestCallDisconnectMidReply(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// The peer disconnects without sending the frame terminator.
		// Both reading and draining the reply encounter unexpected EOF.
		input := strings.NewReader(testutil.OKReply("1"))
		tr := &framedInputTransport{transport.NewFramer(input, io.Discard)}
		s := newSession(tr, WithLogger(nil))
		go s.sendLoop()
		result := make(chan error, 1)
		go func() { result <- s.Call(t.Context(), RawXML("<get/>"), nil) }()
		synctest.Wait() // Let Call register its request before delivering the reply.
		go s.recvLoop()

		err := <-result
		be.True(t, errors.Is(err, io.ErrUnexpectedEOF))
		be.Equal(t, 1, strings.Count(err.Error(), io.ErrUnexpectedEOF.Error()))
	})
}

func TestCallPartialReplyDeadline(t *testing.T) {
	testPartialReplyDeadline(t, func(s *Session, ctx context.Context) error {
		return s.Call(ctx, RawXML("<get/>"), nil)
	})
}

func TestDoPartialReplyDeadline(t *testing.T) {
	for _, op := range []string{"Read", "Decode", "Close"} {
		t.Run(op, func(t *testing.T) {
			testPartialReplyDeadline(t, func(s *Session, ctx context.Context) error {
				msg, err := s.Do(ctx, NewRPC(RawXML("<get/>")))
				if err != nil {
					t.Errorf("Do failed before delivering the reply: %v", err)
					return err
				}
				switch op {
				case "Read":
					_, err := io.ReadAll(msg)
					_ = msg.Close()
					return err
				case "Decode":
					return msg.Decode(&RPCReply{})
				default:
					return msg.Close()
				}
			})
		})
	}
}

func TestCancelAfterDoReply(t *testing.T) {
	for _, op := range []string{"EOF", "Decode", "Close"} {
		t.Run(op, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				tr := testutil.NewTransport(echoHandler)
				defer func() { _ = tr.Close() }()
				s, err := NewSession(tr, WithLogger(nil))
				be.NilErr(t, err)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				msg, err := s.Do(ctx, NewRPC(RawXML("<get/>")))
				be.NilErr(t, err)
				switch op {
				case "EOF":
					_, err = io.ReadAll(msg)
				case "Decode":
					err = msg.Decode(&RPCReply{})
				case "Close":
					err = msg.Close()
				}
				be.NilErr(t, err)
				cancel()
				synctest.Wait()
				be.NilErr(t, msg.Close())
				be.NilErr(t, s.Call(t.Context(), RawXML("<get/>"), nil))
			})
		})
	}
}

func TestCancelUnreadReply(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tr := testutil.NewTransport(echoHandler)
		defer func() { _ = tr.Close() }()
		s, err := NewSession(tr, WithLogger(nil))
		be.NilErr(t, err)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		msg, err := s.Do(ctx, NewRPC(RawXML("<get/>")))
		be.NilErr(t, err)
		defer func() { _ = msg.Close() }()

		// The receive loop is waiting for the first reply to be closed.
		// Cancellation must release it even if nobody is reading the reply.
		pending := make(chan error, 1)
		go func() { pending <- s.Call(t.Context(), RawXML("<get/>"), nil) }()
		synctest.Wait()
		cancel()
		synctest.Wait()
		select {
		case err := <-pending:
			be.True(t, errors.Is(err, ErrClosed))
		default:
			t.Fatal("pending RPC still blocked after cancellation")
		}
		_, err = io.ReadAll(msg)
		be.True(t, errors.Is(err, context.Canceled))
		be.True(t, errors.Is(msg.Close(), context.Canceled))
		be.True(t, errors.Is(s.Err(), context.Canceled))
	})
}

func TestReadAfterMessageClose(t *testing.T) {
	for _, tc := range []struct {
		name    string
		readAll bool
		wantErr error
	}{
		{"partial", false, transport.ErrInvalidIO},
		{"complete", true, io.EOF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tr := testutil.NewTransport(echoHandler)
			defer func() { _ = tr.Close() }()
			s, err := NewSession(tr, WithLogger(nil))
			be.NilErr(t, err)
			msg, err := s.Do(t.Context(), NewRPC(RawXML("<get/>")))
			be.NilErr(t, err)

			buf := make([]byte, 1)
			if tc.readAll {
				_, err = io.ReadAll(msg)
				be.NilErr(t, err)
				// An empty read must not forget that EOF was reached.
				_, err = msg.Read(nil)
			} else {
				_, err = msg.Read(buf)
			}
			be.NilErr(t, err)
			be.NilErr(t, msg.Close())

			n, err := msg.Read(buf)
			be.Equal(t, 0, n)
			be.True(t, errors.Is(err, tc.wantErr))
		})
	}
}

func TestMessageCloseInterruptsRead(t *testing.T) {
	testPartialReply(t, func(s *Session, _ context.Context) error {
		msg, err := s.Do(context.Background(), NewRPC(RawXML("<get/>")))
		if err != nil {
			return err
		}
		read := make(chan error, 1)
		go func() {
			_, err := io.ReadAll(msg)
			read <- err
		}()
		synctest.Wait()
		_ = msg.Close()
		if err := <-read; err == nil {
			return errors.New("incomplete reply read successfully")
		}
		return nil
	}, nil)
}

func testPartialReplyDeadline(t *testing.T, call func(*Session, context.Context) error) {
	t.Helper()
	testPartialReply(t, call, context.DeadlineExceeded)
}

func testPartialReply(t *testing.T, call func(*Session, context.Context) error, wantErr error) {
	t.Helper()
	for _, tc := range []struct {
		name    string
		chunked bool
	}{
		{name: "marked"},
		{name: "chunked", chunked: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client, server := net.Pipe()
				defer func() { _ = client.Close() }()
				defer func() { _ = server.Close() }()
				tr := &pipeTransport{Framer: transport.NewFramer(client, client), Conn: client}
				peer := transport.NewFramer(server, server)
				if tc.chunked {
					tr.Upgrade()
					peer.Upgrade()
				}

				// Start an established session to isolate the RPC exchange.
				session := newSession(tr, WithLogger(nil))
				go session.sendLoop()
				go session.recvLoop()
				go func() {
					r, err := peer.MsgReader()
					be.NilErr(t, err)
					req, err := io.ReadAll(r)
					be.NilErr(t, err)
					be.NilErr(t, r.Close())

					// Fill recvMsg's initial read, then stall the reply drain
					// by withholding the frame terminator.
					reply := fmt.Sprintf(`<rpc-reply xmlns="%s" message-id="%s"><ok/>`,
						NetconfNamespace, testutil.ExtractMessageID(string(req))) + strings.Repeat(" ", 5000)
					if tc.chunked {
						reply = fmt.Sprintf("\n#%d\n%s", len(reply), reply)
					}
					_, err = io.WriteString(server, reply)
					be.NilErr(t, err)
				}()

				ctx, cancel := context.WithTimeout(context.Background(), time.Second)
				defer cancel()
				// Unblock the reader even if the call ignores its deadline.
				defer time.AfterFunc(2*time.Second, func() {
					t.Error("still waiting for the partial reply after the deadline")
					_ = server.Close()
				}).Stop()
				if err := call(session, ctx); !errors.Is(err, wantErr) {
					t.Fatalf("got %v, want %v", err, wantErr)
				}
				select {
				case <-session.Done():
					if wantErr != nil {
						be.True(t, errors.Is(session.Err(), wantErr))
					} else {
						be.Equal(t, ErrClosed, session.Err())
					}
				default:
					t.Error("session still accepting requests after interrupted reply")
				}
			})
		})
	}
}

// closeCountingTransport exposes duplicate closes hidden by testutil.Transport's
// idempotent Close, as an externally supplied transport may not be idempotent.
type closeCountingTransport struct {
	*testutil.Transport
	closes   atomic.Int32
	closeErr error
}

func (tr *closeCountingTransport) Close() error {
	tr.closes.Add(1)
	return errors.Join(tr.Transport.Close(), tr.closeErr)
}

type abortCountingTransport struct {
	*closeCountingTransport
	aborts atomic.Int32
	wait   <-chan struct{}
}

func (tr *abortCountingTransport) Close() error {
	if tr.wait != nil {
		<-tr.wait
	}
	return tr.closeCountingTransport.Close()
}

func (tr *abortCountingTransport) Abort() {
	tr.aborts.Add(1)
	_ = tr.Transport.Close()
}

func TestDeadlineDuringTransportClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		tr := &abortCountingTransport{
			closeCountingTransport: &closeCountingTransport{Transport: testutil.NewTransport(echoHandler)},
			wait:                   release,
		}
		s, err := NewSession(tr, WithLogger(nil))
		be.NilErr(t, err)
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		// The peer replies to close-session, then the transport close stalls.
		err = s.Close(ctx)
		close(release)
		synctest.Wait()
		be.True(t, errors.Is(err, context.DeadlineExceeded))
		be.Equal(t, int32(1), tr.closes.Load())
		be.Equal(t, int32(0), tr.aborts.Load())
	})
}

func TestTransportCleanup(t *testing.T) {
	for _, stage := range []string{"hello timeout", "cancel reply", "cancel close", "graceful close"} {
		t.Run(stage, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				handler := echoHandler
				if stage == "hello timeout" {
					handler = nil
				}
				closeErr := errors.New("transport close failed")
				tr := &abortCountingTransport{closeCountingTransport: &closeCountingTransport{
					Transport: testutil.NewTransport(handler),
					closeErr:  closeErr,
				}}
				s, err := NewSession(tr, WithHelloTimeout(time.Second), WithLogger(nil))
				if stage == "hello timeout" {
					be.True(t, errors.Is(err, context.DeadlineExceeded))
				} else {
					be.NilErr(t, err)
				}
				switch stage {
				case "cancel reply":
					ctx, cancel := context.WithCancel(t.Context())
					msg, err := s.Do(ctx, NewRPC(RawXML("<get/>")))
					be.NilErr(t, err)
					cancel()
					<-s.Done()
					be.True(t, errors.Is(msg.Close(), context.Canceled))
					_ = s.Close(t.Context())
				case "cancel close":
					ctx, cancel := context.WithCancel(t.Context())
					cancel()
					be.True(t, errors.Is(s.Close(ctx), context.Canceled))
				case "graceful close":
					be.True(t, errors.Is(s.Close(t.Context()), closeErr))
				}
				synctest.Wait()
				be.True(t, tr.Closed())
				if stage == "graceful close" {
					be.Equal(t, int32(1), tr.closes.Load())
					be.Equal(t, int32(0), tr.aborts.Load())
				} else {
					be.Equal(t, int32(0), tr.closes.Load())
					be.Equal(t, int32(1), tr.aborts.Load())
				}
			})
		})
	}
}

func TestCloseTransportOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tr := &closeCountingTransport{Transport: testutil.NewTransport(echoHandler)}
		session, err := NewSession(tr)
		be.NilErr(t, err)

		be.NilErr(t, session.Close(context.Background()))
		// Let recvLoop finish its cleanup as well as Session.Close.
		synctest.Wait()
		be.Equal(t, int32(1), tr.closes.Load())
	})
}

func TestHelloTimeoutClosesTransportOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tr := &closeCountingTransport{Transport: testutil.NewTransport(nil)}
		session, err := NewSession(tr, WithHelloTimeout(time.Second))
		be.True(t, errors.Is(err, context.DeadlineExceeded))
		be.Zero(t, session)

		// Include both the timeout callback and NewSession's error cleanup.
		synctest.Wait()
		be.Equal(t, int32(1), tr.closes.Load())
	})
}

func TestClosePreservesReceiveCleanupError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		closeErr := errors.New("transport cleanup failed")
		tr := &closeCountingTransport{
			Transport: testutil.NewTransport(echoHandler),
			closeErr:  closeErr,
		}
		session, err := NewSession(tr)
		be.NilErr(t, err)

		// Simulate the peer disconnecting and let recvLoop perform cleanup
		// before the caller explicitly closes the session.
		be.NilErr(t, tr.Transport.Close())
		synctest.Wait()

		be.True(t, errors.Is(session.Close(context.Background()), closeErr))
		be.Equal(t, int32(1), tr.closes.Load())
	})
}

func TestCloseWithPendingRequests(t *testing.T) {
	// Handler that only responds to hello, not to RPCs
	tt := testutil.NewTransport(func(req string) []string {
		if strings.Contains(req, "<hello") {
			return []string{helloGood}
		}
		return nil // No response for RPCs
	})

	session, err := NewSession(tt)
	be.NilErr(t, err)

	// Start a request in background
	done := make(chan error, 1)
	go func() {
		rpc := NewRPC("test-op")
		_, err := session.Do(context.Background(), rpc)
		done <- err
	}()

	// Give request time to register
	time.Sleep(50 * time.Millisecond)

	// Close without responding
	_ = tt.Close()

	// Request should receive ErrClosed
	select {
	case err := <-done:
		be.Nonzero(t, err)
		be.Equal(t, ErrClosed, err)
	case <-time.After(1 * time.Second):
		t.Fatal("timeout waiting for request to fail")
	}
}

func TestCloseNotifContextCanceled(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	session, err := NewSession(tt)
	be.NilErr(t, err)

	notifCtx := session.notifCtx

	err = session.Close(context.Background())
	be.NilErr(t, err)

	// Notification context should be canceled
	select {
	case <-notifCtx.Done():
		// Expected
	case <-time.After(100 * time.Millisecond):
		t.Fatal("notification context not canceled")
	}
}

func TestConcurrentDo(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	session, err := NewSession(tt)
	be.NilErr(t, err)

	const numRequests = 10

	var wg sync.WaitGroup
	wg.Add(numRequests)
	results := make([]error, numRequests)

	// Send concurrent requests
	for i := range numRequests {
		go func() {
			defer wg.Done()
			rpc := NewRPC("test-op")
			msg, err := session.Do(context.Background(), rpc)
			if err == nil && msg != nil {
				_ = msg.Close()
			}
			results[i] = err
		}()
	}

	wg.Wait()

	// All requests should succeed
	for _, err := range results {
		be.NilErr(t, err)
	}

	_ = tt.Close()
}

func TestConcurrentDoAndNotifications(t *testing.T) {
	received := make(chan string, 10)
	handler := func(ctx context.Context, msg *Message) {
		defer func() {
			_ = msg.Close()
		}()
		received <- "notification"
	}

	rpcCount := 0
	tt := testutil.NewTransport(func(req string) []string {
		if strings.Contains(req, "<hello") {
			return []string{helloGood}
		}
		msgID := testutil.ExtractMessageID(req)
		rpcCount++
		// Interleave notifications with RPC replies
		if rpcCount == 1 {
			return []string{
				`<notification xmlns="urn:ietf:params:xml:ns:netconf:notification:1.0"><eventTime>2024-01-05T12:34:56Z</eventTime></notification>`,
				testutil.OKReply(msgID),
				`<notification xmlns="urn:ietf:params:xml:ns:netconf:notification:1.0"><eventTime>2024-01-05T12:34:57Z</eventTime></notification>`,
			}
		}
		return []string{testutil.OKReply(msgID)}
	})

	session, err := NewSession(tt, WithNotifHandlerFunc(handler))
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()

	// Send RPC
	rpc := NewRPC("test-op")
	msg, err := session.Do(context.Background(), rpc)
	be.NilErr(t, err)
	_ = msg.Close()

	// Should have received both notifications
	select {
	case <-received:
		// Got first notification
	case <-time.After(1 * time.Second):
		t.Fatal("timeout waiting for first notification")
	}

	select {
	case <-received:
		// Got second notification
	case <-time.After(1 * time.Second):
		t.Fatal("timeout waiting for second notification")
	}
}

func TestSessionID(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	session, err := NewSession(tt)
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()

	be.Equal(t, uint64(42), session.SessionID())
}

func TestClientCaps(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	session, err := NewSession(tt)
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()

	caps := session.ClientCapabilities()
	be.Nonzero(t, caps)
	be.True(t, caps.Has(CapNetConf10))
}

func TestServerCaps(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	session, err := NewSession(tt)
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()

	caps := session.ServerCapabilities()
	be.Nonzero(t, caps)
	be.True(t, caps.Has(CapNetConf10))
	be.True(t, caps.Has(CapNetConf11))
}

func TestStartElement(t *testing.T) {
	xmlData := `<?xml version="1.0"?>
	<!-- comment -->
	<root xmlns="test">content</root>`

	decoder := xml.NewDecoder(strings.NewReader(xmlData))
	elem, err := startElement(decoder)

	be.NilErr(t, err)
	be.Equal(t, "root", elem.Name.Local)
	be.Equal(t, "test", elem.Name.Space)
}

func TestStartElementEOF(t *testing.T) {
	xmlData := ``

	decoder := xml.NewDecoder(strings.NewReader(xmlData))
	elem, err := startElement(decoder)

	be.Nonzero(t, err)
	be.Zero(t, elem)
	be.Equal(t, io.EOF, err)
}

func TestGetMessageID(t *testing.T) {
	attrs := []xml.Attr{
		{Name: xml.Name{Local: "xmlns"}, Value: "urn:test"},
		{Name: xml.Name{Local: "message-id"}, Value: "12345"},
		{Name: xml.Name{Local: "other"}, Value: "value"},
	}

	msgID := getMessageID(attrs)
	be.Equal(t, "12345", msgID)
}

func TestGetMessageIDMissing(t *testing.T) {
	attrs := []xml.Attr{
		{Name: xml.Name{Local: "xmlns"}, Value: "urn:test"},
		{Name: xml.Name{Space: "urn:example", Local: "message-id"}, Value: "metadata"},
		{Name: xml.Name{Local: "other"}, Value: "value"},
	}

	msgID := getMessageID(attrs)
	be.Equal(t, "", msgID)
	be.Equal(t, "", (&Message{Attributes: attrs}).MessageID())
}

func TestMsgReaderClose(t *testing.T) {
	buf := strings.NewReader("test content")
	closed := false
	closer := &testCloser{closeFn: func() error {
		closed = true
		return nil
	}}

	reader := &msgReader{
		Reader: buf,
		closer: closer,
		done:   make(chan struct{}),
	}

	err := reader.Close()
	be.NilErr(t, err)
	be.True(t, closed)

	// Check that done channel is closed
	select {
	case <-reader.done:
		// Expected
	case <-time.After(100 * time.Millisecond):
		t.Fatal("done channel not closed")
	}
}

func TestMsgReaderDoubleClose(t *testing.T) {
	buf := strings.NewReader("test content")
	closeCount := 0
	closer := &testCloser{closeFn: func() error {
		closeCount++
		return nil
	}}

	reader := &msgReader{
		Reader: buf,
		closer: closer,
		done:   make(chan struct{}),
	}

	_ = reader.Close()
	_ = reader.Close()

	// Should only close once due to sync.Once
	be.Equal(t, 1, closeCount)
}

type testCloser struct {
	closeFn func() error
}

func (tc *testCloser) Close() error {
	if tc.closeFn != nil {
		return tc.closeFn()
	}
	return nil
}

func TestNotificationMessageNotClosed(t *testing.T) {
	handlerCalled := make(chan bool, 1)
	handler := func(ctx context.Context, msg *Message) {
		// Intentionally don't close the message
		handlerCalled <- true
	}

	tt := testutil.NewTransport(echoHandler)

	_, err := NewSession(tt, WithNotifHandlerFunc(handler))
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()

	// Push a notification
	tt.Push(`<notification xmlns="urn:ietf:params:xml:ns:netconf:notification:1.0">
		<eventTime>2024-01-05T12:34:56Z</eventTime>
	</notification>`)

	// Wait for handler to be called
	select {
	case <-handlerCalled:
		// Handler was called, message should be auto-closed
	case <-time.After(1 * time.Second):
		t.Fatal("handler not called")
	}

	// Give time for auto-close
	time.Sleep(50 * time.Millisecond)
}

func TestNotificationConcurrent(t *testing.T) {
	var count atomic.Int32
	handler := func(ctx context.Context, msg *Message) {
		defer func() {
			_ = msg.Close()
		}()
		count.Add(1)
	}

	tt := testutil.NewTransport(echoHandler)

	_, err := NewSession(tt, WithNotifHandlerFunc(handler))
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()

	// Push 5 notifications
	for range 5 {
		tt.Push(`<notification xmlns="urn:ietf:params:xml:ns:netconf:notification:1.0">
			<eventTime>2024-01-05T12:34:56Z</eventTime>
		</notification>`)
	}

	// Wait for all notifications to be processed
	time.Sleep(200 * time.Millisecond)

	be.Equal(t, int32(5), count.Load())
}

// upgradableTransport is a test transport that supports Upgrade()
type upgradableTransport struct {
	*testutil.Transport
	upgraded bool
}

func (u *upgradableTransport) Upgrade() {
	u.upgraded = true
}

func TestHandshakeUpgrade(t *testing.T) {
	tt := testutil.NewTransport(func(req string) []string {
		return []string{`<hello xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">
			<capabilities>
				<capability>urn:ietf:params:netconf:base:1.0</capability>
				<capability>urn:ietf:params:netconf:base:1.1</capability>
			</capabilities>
			<session-id>42</session-id>
		</hello>`}
	})
	ut := &upgradableTransport{Transport: tt}

	// Client also supports 1.1 by default
	session, err := NewSession(ut)
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()
	be.Nonzero(t, session)

	// Transport should have been upgraded
	be.True(t, ut.upgraded)
}

func TestHandshakeNoUpgradeWhenServerLacks11(t *testing.T) {
	tt := testutil.NewTransport(func(req string) []string {
		return []string{`<hello xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">
			<capabilities>
				<capability>urn:ietf:params:netconf:base:1.0</capability>
			</capabilities>
			<session-id>42</session-id>
		</hello>`}
	})
	ut := &upgradableTransport{Transport: tt}

	session, err := NewSession(ut)
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()
	be.Nonzero(t, session)

	// Transport should NOT have been upgraded
	be.False(t, ut.upgraded)
}

// errorTransport returns an error on Close()
type errorTransport struct {
	*testutil.Transport
	closeErr error
}

func (e *errorTransport) Close() error {
	_ = e.Transport.Close()
	return e.closeErr
}

func TestCloseTransportError(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)
	customErr := errors.New("custom transport error")
	et := &errorTransport{Transport: tt, closeErr: customErr}

	session, err := NewSession(et)
	be.NilErr(t, err)

	err = session.Close(context.Background())
	be.Nonzero(t, err)
	be.True(t, errors.Is(err, customErr))
	be.Equal(t, ErrClosed, session.Err())
}

func TestNotificationHandler(t *testing.T) {
	received := make(chan string, 10)

	handler := func(ctx context.Context, msg *Message) {
		defer func() { _ = msg.Close() }()

		var notif Notification
		if err := msg.Decode(&notif); err != nil {
			t.Logf("notification handler decode failure: %v", err)
			return
		}

		received <- notif.EventTime.Format(time.RFC3339)
	}

	tt := testutil.NewTransport(echoHandler)

	session, err := NewSession(tt, WithNotifHandlerFunc(handler))
	be.NilErr(t, err)
	be.Nonzero(t, session.notifHandler)

	// Push an unsolicited notification
	tt.Push(`<notification xmlns="urn:ietf:params:xml:ns:netconf:notification:1.0">
  <eventTime>2024-01-05T12:34:56Z</eventTime>
</notification>`)

	// Wait for notification to be received
	select {
	case eventTime := <-received:
		be.Equal(t, "2024-01-05T12:34:56Z", eventTime)
	case <-time.After(1 * time.Second):
		t.Fatal("timeout waiting for notification")
	}

	_ = tt.Close()
}

func TestNotificationHandlerContextCanceled(t *testing.T) {
	handler := func(ctx context.Context, msg *Message) {
		defer func() { _ = msg.Close() }()
	}

	tt := testutil.NewTransport(echoHandler)

	session, err := NewSession(tt, WithNotifHandlerFunc(handler))
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()

	// Verify context is not cancelled initially
	select {
	case <-session.notifCtx.Done():
		t.Fatal("notification context should not be cancelled initially")
	default:
		// Expected
	}

	// Close session and verify context is cancelled
	_ = session.Close(context.Background())

	select {
	case <-session.notifCtx.Done():
		// Expected - context should be cancelled
	case <-time.After(100 * time.Millisecond):
		t.Fatal("notification context not cancelled after session close")
	}
}

func TestNotificationDecoding(t *testing.T) {
	// Test that Notification struct properly decodes
	xmlData := `<notification xmlns="urn:ietf:params:xml:ns:netconf:notification:1.0">
  <eventTime>2024-01-05T12:34:56Z</eventTime>
  <event xmlns="urn:example:event">
    <severity>critical</severity>
  </event>
</notification>`

	var notif Notification
	err := xml.Unmarshal([]byte(xmlData), &notif)
	be.NilErr(t, err)
	be.Equal(t, "2024-01-05T12:34:56Z", notif.EventTime.Format(time.RFC3339))
}

func TestNotificationWithoutHandler(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	// Create session WITHOUT notification handler
	session, err := NewSession(tt)
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()
	be.Zero(t, session.notifHandler)

	// Verify we can still use the session normally
	be.Nonzero(t, session.notifCtx)
	be.Nonzero(t, session.notifCancel)
}

func TestWithHelloTimeout(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	session, err := NewSession(tt, WithHelloTimeout(5*time.Second))
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()

	be.Equal(t, 5*time.Second, session.helloTimeout)
}

func TestWithHelloTimeoutDefault(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	session, err := NewSession(tt)
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()

	be.Equal(t, DefaultHelloTimeout, session.helloTimeout)
	be.Equal(t, DefaultMaxReplySize, session.maxReplySize)
}

func TestHelloTimeoutExpired(t *testing.T) {
	// Handler that never responds to hello
	tt := testutil.NewTransport(func(req string) []string {
		return nil // No response
	})

	// Use a very short timeout
	_, err := NewSession(tt, WithHelloTimeout(50*time.Millisecond))
	be.Nonzero(t, err)
	be.In(t, "context deadline exceeded", err.Error())

	// Transport should be closed on error
	be.True(t, tt.Closed())
}

func TestHelloTimeoutDisabled(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	// Timeout of 0 means no timeout
	session, err := NewSession(tt, WithHelloTimeout(0))
	be.NilErr(t, err)
	defer func() { _ = tt.Close() }()

	be.Equal(t, time.Duration(0), session.helloTimeout)
}

func TestConcurrentDoAndClose(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	session, err := NewSession(tt)
	be.NilErr(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	const numRequests = 100
	var ready, wg sync.WaitGroup
	ready.Add(numRequests)
	wg.Add(numRequests)

	// Start concurrent Do() calls
	for range numRequests {
		go func() {
			defer wg.Done()
			ready.Done()
			for {
				msg, err := session.Do(ctx, NewRPC("test-op"))
				if err != nil {
					be.True(t, errors.Is(err, ErrClosed) || errors.Is(err, io.EOF))
					return
				}
				_ = msg.Close()
			}
		}()
	}

	// Close while Do() calls are in flight
	ready.Wait()
	err = session.Close(ctx)
	be.NilErr(t, err)

	// Should not panic or deadlock
	wg.Wait()
}

func TestQueueDrainsBeforeClose(t *testing.T) {
	// Track how many messages were processed
	var processed atomic.Int32
	tt := testutil.NewTransport(func(req string) []string {
		if strings.Contains(req, "<hello") {
			return []string{helloGood}
		}
		if !strings.Contains(req, "close-session") {
			processed.Add(1)
		}
		msgID := testutil.ExtractMessageID(req)
		return []string{testutil.OKReply(msgID)}
	})

	session, err := NewSession(tt)
	be.NilErr(t, err)

	const numRequests = 10
	var wg sync.WaitGroup
	wg.Add(numRequests)

	// Queue up multiple requests
	for range numRequests {
		go func() {
			defer wg.Done()
			rpc := NewRPC("test-op")
			msg, err := session.Do(context.Background(), rpc)
			if err == nil && msg != nil {
				_ = msg.Close()
			}
		}()
	}

	// Wait for all to queue/complete
	wg.Wait()

	// Close and verify all messages were processed
	err = session.Close(context.Background())
	be.NilErr(t, err)

	// All requests should have been processed
	be.Equal(t, int32(numRequests), processed.Load())
}

func TestDoWhileClosing(t *testing.T) {
	// Handler that delays to ensure we catch the closing state
	tt := testutil.NewTransport(func(req string) []string {
		if strings.Contains(req, "<hello") {
			return []string{helloGood}
		}
		time.Sleep(50 * time.Millisecond)
		msgID := testutil.ExtractMessageID(req)
		return []string{testutil.OKReply(msgID)}
	})

	session, err := NewSession(tt)
	be.NilErr(t, err)

	// Start a request
	go func() {
		rpc := NewRPC("test-op")
		msg, _ := session.Do(context.Background(), rpc)
		if msg != nil {
			_ = msg.Close()
		}
	}()

	// Give it time to start
	time.Sleep(10 * time.Millisecond)

	// Start closing
	closeDone := make(chan error, 1)
	go func() {
		closeDone <- session.Close(context.Background())
	}()

	// Try to send another request while closing
	rpc := NewRPC("test-op-2")
	msg, err := session.Do(context.Background(), rpc)
	be.NilErr(t, err)

	// Either succeeds if queued before close, or fails with ErrClosed
	if msg != nil {
		_ = msg.Close()
	}
	// Don't assert on error - it's a race whether we queue before close

	// Close should complete without hanging
	select {
	case err := <-closeDone:
		be.NilErr(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("Close() hung")
	}
}

func TestQueueSendContextCanceled(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	session, err := NewSession(tt)
	be.NilErr(t, err)
	defer func() { _ = session.Close(context.Background()) }()

	// Create a context that's already cancelled
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// Should fail immediately with context.Canceled
	rpc := NewRPC("test-op")
	msg, err := session.Do(ctx, rpc)
	be.Nonzero(t, err)
	be.Zero(t, msg)
	be.Equal(t, context.Canceled, err)
}

func TestDoAfterClose(t *testing.T) {
	tt := testutil.NewTransport(echoHandler)

	session, err := NewSession(tt)
	be.NilErr(t, err)

	// Close the session
	err = session.Close(context.Background())
	be.NilErr(t, err)

	// Try to send a request after close
	rpc := NewRPC("test-op")
	msg, err := session.Do(context.Background(), rpc)
	be.Nonzero(t, err)
	be.Zero(t, msg)
	be.Equal(t, ErrClosed, err)
}

func BenchmarkBuiltinReplies(b *testing.B) {
	for _, tc := range []struct {
		name string
		body string
		dst  any
	}{{"ok", "<ok/>", &OKReply{}}, {"envelope", "<ok/>", &RPCReply{}}, {"raw", "<data>" + strings.Repeat("x", 128*1024) + "</data>", new(RawXML)}} {
		b.Run(tc.name, func(b *testing.B) {
			payload := []byte(testutil.Reply("1", tc.body))
			s := benchmarkSession(b, payload, true)
			b.ReportAllocs()
			for b.Loop() {
				s.seq.Store(0)
				if err := s.Call(b.Context(), "<get/>", tc.dst); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestBuiltinReplyDestinations(t *testing.T) {
	const warning = "<rpc-error><error-severity>warning</error-severity></rpc-error>"
	const failure = "<rpc-error><error-severity>error</error-severity></rpc-error>"
	body := "<ok/>" + warning
	tr := testutil.NewTransport(func(req string) []string {
		if strings.Contains(req, "<hello") {
			return []string{helloGood}
		}
		return []string{testutil.Reply(testutil.ExtractMessageID(req), body)}
	})
	s, err := NewSession(tr, WithLogger(nil))
	be.NilErr(t, err)
	defer func() { _ = tr.Close() }()
	var ok OKReply
	var envelope RPCReply
	var raw RawXML
	for _, dst := range []any{&ok, &envelope, &raw} {
		be.NilErr(t, s.Call(t.Context(), "<get/>", dst))
	}
	be.True(t, bool(ok.OK))
	be.Equal(t, 1, len(ok.RPCErrors))
	be.Equal(t, 1, len(envelope.RPCErrors))
	be.Equal(t, body, string(raw))
	id := envelope.MessageID
	body = "<data/>" + failure
	for _, dst := range []any{&ok, &envelope, &raw} {
		err = s.Call(t.Context(), "<get/>", dst)
		_, isRPC := errors.AsType[RPCErrors](err)
		be.True(t, isRPC)
	}
	be.True(t, bool(ok.OK))
	be.Equal(t, id, envelope.MessageID)
	be.Equal(t, "<ok/>"+warning, string(raw))
}
