package rpc

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/carlmjohnson/be"
	"nemith.io/netconf"
	"nemith.io/netconf/pool"
	"nemith.io/netconf/testutil"
	"nemith.io/netconf/transport"
)

func poolTransport(handler testutil.RequestHandler) *testutil.Transport {
	return testutil.NewTransport(func(req string) []string {
		if strings.Contains(req, "<hello") {
			return []string{`<hello xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">
<capabilities><capability>urn:ietf:params:netconf:base:1.0</capability></capabilities>
<session-id>42</session-id></hello>`}
		}
		if handler != nil {
			return handler(req)
		}
		return []string{testutil.OKReply(testutil.ExtractMessageID(req))}
	})
}

func testPool(t *testing.T, newTransport func(context.Context) (transport.Transport, error), opts ...pool.Option) *pool.Pool {
	t.Helper()
	opts = append(opts, pool.WithSessionOptions(netconf.WithLogger(nil)))
	p := pool.New(newTransport, opts...)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = p.Close(ctx)
	})
	return p
}

func TestPoolReuse(t *testing.T) {
	var opened atomic.Int64
	p := testPool(t, func(context.Context) (transport.Transport, error) {
		opened.Add(1)
		return poolTransport(func(req string) []string {
			return []string{testutil.Reply(testutil.ExtractMessageID(req), "<data><value>42</value></data>")}
		}), nil
	})
	be.Equal(t, int64(0), opened.Load())
	s, err := p.Acquire(t.Context())
	be.NilErr(t, err)
	be.Equal(t, uint64(42), s.SessionID())
	data, err := (&Get{}).Call(t.Context(), s)
	be.NilErr(t, err)
	be.Equal(t, "<value>42</value>", string(data))
	s.Release()
	s.Release()
	be.Equal(t, uint64(42), s.SessionID())
	be.True(t, errors.Is(s.Call(t.Context(), "<get/>", nil), pool.ErrReleased))
	_, err = s.Do(t.Context(), netconf.NewRPC("<get/>"))
	be.True(t, errors.Is(err, pool.ErrReleased))

	s2, err := p.Acquire(t.Context())
	be.NilErr(t, err)
	be.Equal(t, s.SessionID(), s2.SessionID())
	be.NilErr(t, s.Close(t.Context()))
	be.NilErr(t, s2.Call(t.Context(), "<get/>", nil))
	s2.Release()
	data, err = (&Get{}).Call(t.Context(), p)
	be.NilErr(t, err)
	be.Equal(t, "<value>42</value>", string(data))
	be.Equal(t, int64(1), opened.Load())
}

func TestPoolInvalidOptions(t *testing.T) {
	for _, tc := range []struct {
		name string
		call func()
	}{
		{
			name: "nil factory",
			call: func() { pool.New(nil) },
		},
		{
			name: "zero limit",
			call: func() { pool.WithMaxSessions(0) },
		},
		{
			name: "negative limit",
			call: func() { pool.WithMaxSessions(-1) },
		},
		{
			name: "nil retry policy",
			call: func() { pool.WithAcquireRetry(nil) },
		},
		{
			name: "negative idle timeout",
			call: func() { pool.WithIdleTimeout(-time.Second) },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				be.Nonzero(t, recover())
			}()
			tc.call()
		})
	}
}

func TestPoolCapacity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var opened atomic.Int64
		p := testPool(t, func(context.Context) (transport.Transport, error) {
			opened.Add(1)
			return poolTransport(nil), nil
		}, pool.WithMaxSessions(2))
		a, err := p.Acquire(t.Context())
		be.NilErr(t, err)
		b, err := p.Acquire(t.Context())
		be.NilErr(t, err)
		acquired := make(chan *pool.Session, 1)
		go func() {
			s, err := p.Acquire(t.Context())
			be.NilErr(t, err)
			acquired <- s
		}()
		synctest.Wait()
		be.Equal(t, 0, len(acquired))
		be.Equal(t, int64(2), opened.Load())
		a.Release()
		c := <-acquired
		be.Equal(t, int64(2), opened.Load())
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		_, err = p.Acquire(ctx)
		be.True(t, errors.Is(err, context.Canceled))
		b.Release()
		c.Release()
	})
}

func TestPoolReleaseDuringCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		continueReply := make(chan struct{})
		p := testPool(t, func(context.Context) (transport.Transport, error) {
			return poolTransport(func(req string) []string {
				if !strings.Contains(req, "close-session") {
					<-continueReply
				}
				return []string{testutil.OKReply(testutil.ExtractMessageID(req))}
			}), nil
		})
		s, err := p.Acquire(t.Context())
		be.NilErr(t, err)
		called := make(chan error, 1)
		go func() { called <- s.Call(t.Context(), "<get/>", nil) }()
		synctest.Wait()
		s.Release()
		acquired := make(chan *pool.Session, 1)
		go func() {
			s, err := p.Acquire(t.Context())
			be.NilErr(t, err)
			acquired <- s
		}()
		synctest.Wait()
		be.Equal(t, 0, len(acquired))
		close(continueReply)
		be.NilErr(t, <-called)
		(<-acquired).Release()
	})
}

func TestPoolRawReply(t *testing.T) {
	p := testPool(t, func(context.Context) (transport.Transport, error) {
		return poolTransport(nil), nil
	})
	s, err := p.Acquire(t.Context())
	be.NilErr(t, err)
	msg, err := s.Do(t.Context(), netconf.NewRPC("<get/>"))
	be.NilErr(t, err)
	raw, err := io.ReadAll(msg)
	be.NilErr(t, err)
	be.True(t, strings.Contains(string(raw), "<ok/>"))
	be.NilErr(t, msg.Close())
	s.Release()
	be.NilErr(t, p.Call(t.Context(), "<get/>", nil))
}

func TestPoolReplaceSession(t *testing.T) {
	for _, reason := range []string{"close", "disconnect", "rpc-error", "bad-xml"} {
		t.Run(reason, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var opened atomic.Int64
				var tr *testutil.Transport
				p := testPool(t, func(context.Context) (transport.Transport, error) {
					opened.Add(1)
					tr = poolTransport(func(req string) []string {
						body := "<ok/>"
						if !strings.Contains(req, "close-session") {
							switch reason {
							case "rpc-error":
								body = `<rpc-error><error-type>protocol</error-type><error-tag>operation-failed</error-tag><error-severity>error</error-severity></rpc-error>`
							case "bad-xml":
								body = "<data>"
							}
						}
						return []string{testutil.Reply(testutil.ExtractMessageID(req), body)}
					})
					return tr, nil
				})
				s, err := p.Acquire(t.Context())
				be.NilErr(t, err)
				switch reason {
				case "close":
					be.NilErr(t, s.Close(t.Context()))
					be.Equal(t, uint64(42), s.SessionID())
					s.Release()
				case "disconnect":
					s.Release()
					be.NilErr(t, tr.Close())
					synctest.Wait()
				default:
					be.Nonzero(t, s.Call(t.Context(), "<get/>", nil))
					s.Release()
				}
				s, err = p.Acquire(t.Context())
				be.NilErr(t, err)
				want := int64(2)
				if reason == "rpc-error" {
					want = 1
				}
				be.Equal(t, want, opened.Load())
				s.Release()
			})
		})
	}
}

func TestPoolDoesNotRetryRPC(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var writes atomic.Int64
		p := testPool(t, func(context.Context) (transport.Transport, error) {
			var tr *testutil.Transport
			tr = poolTransport(func(string) []string {
				writes.Add(1)
				_ = tr.Close()
				return nil
			})
			return tr, nil
		}, pool.WithAcquireRetry(func(int, error) (time.Duration, bool) {
			t.Error("RPC failure reached acquisition retry policy")
			return 0, false
		}))
		be.Nonzero(t, p.Call(t.Context(), "<edit-config/>", nil))
		be.Equal(t, int64(1), writes.Load())
	})
}

func TestPoolCanceledSetup(t *testing.T) {
	for _, stage := range []string{"dial", "hello"} {
		t.Run(stage, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var tr *testutil.Transport
				var opened atomic.Int64
				p := testPool(t, func(ctx context.Context) (transport.Transport, error) {
					if opened.Add(1) == 1 {
						if stage == "dial" {
							<-ctx.Done()
							return nil, ctx.Err()
						}
						tr = testutil.NewTransport(nil)
						return tr, nil
					}
					return poolTransport(nil), nil
				})
				ctx, cancel := context.WithCancel(t.Context())
				result := make(chan error, 1)
				go func() {
					_, err := p.Acquire(ctx)
					result <- err
				}()
				synctest.Wait()
				cancel()
				be.True(t, errors.Is(<-result, context.Canceled))
				if tr != nil {
					be.True(t, tr.Closed())
				}
				s, err := p.Acquire(t.Context())
				be.NilErr(t, err)
				s.Release()
			})
		})
	}
}

func TestPoolClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tr := poolTransport(nil)
		p := testPool(t, func(context.Context) (transport.Transport, error) {
			return tr, nil
		})
		s, err := p.Acquire(t.Context())
		be.NilErr(t, err)
		waiting := make(chan error, 1)
		go func() {
			_, err := p.Acquire(t.Context())
			waiting <- err
		}()
		synctest.Wait()
		be.NilErr(t, p.Close(t.Context()))
		be.True(t, errors.Is(<-waiting, pool.ErrClosed))
		be.True(t, tr.Closed())
		be.Nonzero(t, s.Call(t.Context(), "<get/>", nil))
		s.Release()
		be.True(t, errors.Is(p.Call(t.Context(), "<get/>", nil), pool.ErrClosed))
		be.NilErr(t, p.Close(t.Context()))
	})
}

func TestPoolReleaseDuringClose(t *testing.T) {
	for _, mode := range []string{"release", "call", "canceled-call"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				requests := make(chan string, 1)
				tr := poolTransport(func(req string) []string {
					requests <- req
					return nil
				})
				p := testPool(t, func(context.Context) (transport.Transport, error) {
					return tr, nil
				})
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				var s *pool.Session
				var callRequest string
				called := make(chan error, 1)
				if mode == "release" {
					var err error
					s, err = p.Acquire(ctx)
					be.NilErr(t, err)
				} else {
					go func() { called <- p.Call(ctx, "<get/>", nil) }()
					callRequest = <-requests
				}

				closing := make(chan error, 1)
				go func() { closing <- p.Close(t.Context()) }()
				closeRequest := <-requests
				be.In(t, "close-session", closeRequest)
				switch mode {
				case "release":
					s.Release()
				case "call":
					tr.Push(testutil.OKReply(testutil.ExtractMessageID(callRequest)))
					be.NilErr(t, <-called)
				case "canceled-call":
					cancel()
					be.True(t, errors.Is(<-called, context.Canceled))
				}
				synctest.Wait()
				be.Equal(t, 0, len(closing))
				be.False(t, tr.Closed())
				tr.Push(testutil.OKReply(testutil.ExtractMessageID(closeRequest)))
				be.NilErr(t, <-closing)
				be.True(t, tr.Closed())
			})
		})
	}
}

func TestPoolClosePendingSetup(t *testing.T) {
	for _, stage := range []string{"dial", "hello", "late-dial"} {
		t.Run(stage, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var tr *testutil.Transport
				finishDial := make(chan struct{})
				p := testPool(t, func(ctx context.Context) (transport.Transport, error) {
					switch stage {
					case "dial":
						<-ctx.Done()
						return nil, ctx.Err()
					case "late-dial":
						<-finishDial
					}
					tr = testutil.NewTransport(nil)
					return tr, nil
				})
				acquired := make(chan error, 1)
				go func() {
					_, err := p.Acquire(t.Context())
					acquired <- err
				}()
				synctest.Wait()
				ctx, cancel := context.WithTimeout(t.Context(), time.Second)
				defer cancel()
				err := p.Close(ctx)
				if stage == "late-dial" {
					be.True(t, errors.Is(err, context.DeadlineExceeded))
					close(finishDial)
				} else {
					be.NilErr(t, err)
				}
				be.True(t, errors.Is(<-acquired, pool.ErrClosed))
				if tr != nil {
					be.True(t, tr.Closed())
				}
				be.NilErr(t, p.Close(t.Context()))
			})
		})
	}
}

func TestPoolCloseDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tr := poolTransport(func(string) []string { return nil })
		p := testPool(t, func(context.Context) (transport.Transport, error) {
			return tr, nil
		})
		s, err := p.Acquire(t.Context())
		be.NilErr(t, err)
		called := make(chan error, 1)
		go func() { called <- s.Call(t.Context(), "<get/>", nil) }()
		synctest.Wait()
		closing := make(chan error, 1)
		go func() { closing <- s.Close(t.Context()) }()
		synctest.Wait()
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		be.True(t, errors.Is(p.Close(ctx), context.DeadlineExceeded))
		be.Nonzero(t, <-closing)
		be.Nonzero(t, <-called)
		be.True(t, tr.Closed())
		s.Release()
	})
}

type poolUpgradeTransport struct {
	*testutil.Transport
	upgraded atomic.Bool
}

func (t *poolUpgradeTransport) Upgrade() { t.upgraded.Store(true) }

func TestPoolFramingUpgrade(t *testing.T) {
	tr := &poolUpgradeTransport{Transport: testutil.NewTransport(func(req string) []string {
		if strings.Contains(req, "<hello") {
			return []string{`<hello xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">
<capabilities><capability>urn:ietf:params:netconf:base:1.1</capability></capabilities>
<session-id>42</session-id></hello>`}
		}
		return []string{testutil.OKReply(testutil.ExtractMessageID(req))}
	})}
	p := testPool(t, func(context.Context) (transport.Transport, error) {
		return tr, nil
	})
	be.NilErr(t, p.Call(t.Context(), "<get/>", nil))
	be.True(t, tr.upgraded.Load())
}

func TestPoolOpenFailure(t *testing.T) {
	var attempts atomic.Int64
	want := errors.New("dial failed")
	p := testPool(t, func(context.Context) (transport.Transport, error) {
		if attempts.Add(1) == 1 {
			return nil, want
		}
		return poolTransport(nil), nil
	})
	be.True(t, errors.Is(p.Call(t.Context(), "<get/>", nil), want))
	be.Equal(t, int64(1), attempts.Load())
	be.NilErr(t, p.Call(t.Context(), "<get/>", nil))
	be.Equal(t, int64(2), attempts.Load())
}

func TestPoolAcquireRetry(t *testing.T) {
	for _, stage := range []string{"dial", "hello"} {
		t.Run(stage, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var attempts int
				var retries []int
				var failed *testutil.Transport
				want := errors.New("dial failed")
				p := testPool(t, func(context.Context) (transport.Transport, error) {
					attempts++
					if attempts < 3 {
						if stage == "dial" {
							return nil, want
						}
						failed = testutil.NewTransport(func(string) []string {
							return []string{"<broken>"}
						})
						return failed, nil
					}
					return poolTransport(nil), nil
				}, pool.WithAcquireRetry(func(attempt int, err error) (time.Duration, bool) {
					if stage == "dial" {
						be.True(t, errors.Is(err, want))
					} else {
						be.True(t, failed.Closed())
					}
					retries = append(retries, attempt)
					return time.Duration(attempt) * time.Second, attempt < 3
				}))
				start := time.Now()
				be.NilErr(t, p.Call(t.Context(), "<get/>", nil))
				be.Equal(t, 3, attempts)
				be.DeepEqual(t, []int{1, 2}, retries)
				be.Equal(t, 3*time.Second, time.Since(start))
			})
		})
	}
}

func TestPoolAcquireRetryLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var attempts int
		want := errors.New("dial failed")
		p := testPool(t, func(context.Context) (transport.Transport, error) {
			attempts++
			return nil, want
		}, pool.WithAcquireRetry(func(attempt int, err error) (time.Duration, bool) {
			be.True(t, errors.Is(err, want))
			return time.Second, attempt < 3
		}))
		start := time.Now()
		be.True(t, errors.Is(p.Call(t.Context(), "<get/>", nil), want))
		be.Equal(t, 3, attempts)
		be.Equal(t, 2*time.Second, time.Since(start))
	})
}

func TestPoolAcquireRetryCancellation(t *testing.T) {
	for _, stop := range []string{"context", "deadline", "pool"} {
		t.Run(stop, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var attempts atomic.Int64
				p := testPool(t, func(context.Context) (transport.Transport, error) {
					attempts.Add(1)
					return nil, errors.New("dial failed")
				}, pool.WithAcquireRetry(func(int, error) (time.Duration, bool) {
					return time.Hour, true
				}))
				ctx, cancel := context.WithTimeout(t.Context(), time.Second)
				defer cancel()
				result := make(chan error, 1)
				go func() {
					_, err := p.Acquire(ctx)
					result <- err
				}()
				synctest.Wait()
				want := error(context.DeadlineExceeded)
				switch stop {
				case "context":
					cancel()
					want = context.Canceled
				case "pool":
					be.NilErr(t, p.Close(t.Context()))
					want = pool.ErrClosed
				}
				be.True(t, errors.Is(<-result, want))
				be.Equal(t, int64(1), attempts.Load())
			})
		})
	}
}

func TestPoolIdleTimeout(t *testing.T) {
	for _, timeout := range []time.Duration{0, time.Second} {
		t.Run(timeout.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var created []*testutil.Transport
				p := testPool(t, func(context.Context) (transport.Transport, error) {
					tr := poolTransport(nil)
					created = append(created, tr)
					return tr, nil
				}, pool.WithIdleTimeout(timeout))
				be.NilErr(t, p.Call(t.Context(), "<get/>", nil))
				time.Sleep(2 * time.Second)
				synctest.Wait()
				be.Equal(t, timeout > 0, created[0].Closed())
				be.NilErr(t, p.Call(t.Context(), "<get/>", nil))
				want := 1
				if timeout > 0 {
					want = 2
				}
				be.Equal(t, want, len(created))
			})
		})
	}
}

func TestPoolIdleTimeoutResetsOnRelease(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tr := poolTransport(nil)
		p := testPool(t, func(context.Context) (transport.Transport, error) {
			return tr, nil
		}, pool.WithIdleTimeout(10*time.Second))
		s, err := p.Acquire(t.Context())
		be.NilErr(t, err)
		time.Sleep(20 * time.Second)
		be.False(t, tr.Closed())
		s.Release()
		time.Sleep(5 * time.Second)
		s, err = p.Acquire(t.Context())
		be.NilErr(t, err)
		time.Sleep(20 * time.Second)
		be.False(t, tr.Closed())
		be.NilErr(t, s.Call(t.Context(), "<get/>", nil))
		s.Release()
		time.Sleep(9 * time.Second)
		be.False(t, tr.Closed())
		time.Sleep(time.Second)
		synctest.Wait()
		be.True(t, tr.Closed())
	})
}

func TestPoolCloseStopsIdleExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tr := poolTransport(nil)
		p := testPool(t, func(context.Context) (transport.Transport, error) {
			return tr, nil
		}, pool.WithIdleTimeout(time.Hour))
		be.NilErr(t, p.Call(t.Context(), "<get/>", nil))
		be.NilErr(t, p.Close(t.Context()))
		be.True(t, tr.Closed())
	})
}

func mockSession(t *testing.T, rpcReplyInnerXML string) (*netconf.Session, *testutil.Transport) {
	tr := testutil.NewTransport(func(req string) []string {
		// Respond to hello
		if strings.Contains(req, "<hello") {
			return []string{`
				<hello xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">
					<capabilities>
						<capability>urn:ietf:params:netconf:base:1.0</capability>
					</capabilities>
					<session-id>42</session-id>
				</hello>`}
		}
		// Respond to RPC
		msgID := testutil.ExtractMessageID(req)
		return []string{fmt.Sprintf(`
			<rpc-reply message-id="%s" xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">
				%s
			</rpc-reply>`, msgID, rpcReplyInnerXML)}
	})

	// Create Session
	// This will immediately consume the first message (Server Hello)
	// and write the Client Hello to tr.outputs[0].
	s, err := netconf.NewSession(tr)
	be.NilErr(t, err)

	return s, tr
}

func TestUnmarshalOk(t *testing.T) {
	tt := []struct {
		name  string
		input string
		want  bool
	}{
		{"selfclosing", "<foo>><ok/></foo>", true},
		{"missing", "<foo></foo>", false},
		{"closetag", "<foo><ok></ok></foo>", true},
	}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			var v struct {
				XMLName xml.Name   `xml:"foo"`
				Ok      ExtantBool `xml:"ok"`
			}

			err := xml.Unmarshal([]byte(tc.input), &v)
			be.NilErr(t, err)
			be.Equal(t, tc.want, bool(v.Ok))
		})
	}
}

func TestGet_MarshalXML(t *testing.T) {
	tests := []struct {
		name     string
		op       Get
		expected string
	}{
		{
			name:     "noFilter",
			op:       Get{},
			expected: `<get xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"></get>`,
		},
		{
			name: "withFilter",
			op: Get{
				Filter: SubtreeFilter(`<interfaces/>`),
			},
			expected: `<get xmlns="urn:ietf:params:xml:ns:netconf:base:1.0"><filter type="subtree"><interfaces/></filter></get>`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := xml.Marshal(&tt.op)
			be.NilErr(t, err)
			be.Equal(t, tt.expected, string(out))
		})
	}
}

func TestGet_Call(t *testing.T) {
	const rpcReplyData = `<data><interfaces><interface><name>eth0</name></interface></interfaces></data>`

	sess, _ := mockSession(t, rpcReplyData)

	getOp := &Get{}
	data, err := getOp.Call(context.Background(), sess)
	be.NilErr(t, err)

	expectedData := `<interfaces><interface><name>eth0</name></interface></interfaces>`
	be.Equal(t, expectedData, string(data))
}
