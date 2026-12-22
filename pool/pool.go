// Package pool manages reusable NETCONF sessions for a single device.
//
// This package is experimental. Its API may change incompatibly in future releases.
package pool

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"nemith.io/netconf"
	"nemith.io/netconf/transport"
)

var (
	ErrClosed   = errors.New("netconf pool: closed")
	ErrReleased = errors.New("netconf pool: session released")
)

type config struct {
	maxSessions    int
	acquireRetry   func(int, error) (time.Duration, bool)
	idleTimeout    time.Duration
	sessionOptions []netconf.SessionOption
}

// Option configures a pool.
type Option interface {
	apply(*config)
}

type maxSessionsOpt int

func (o maxSessionsOpt) apply(cfg *config) {
	cfg.maxSessions = int(o)
}

// WithMaxSessions limits the number of sessions. The default is one.
// It panics if n is less than one.
func WithMaxSessions(n int) Option {
	if n < 1 {
		panic("netconf pool: MaxSessions must be positive")
	}
	return maxSessionsOpt(n)
}

type acquireRetryOpt func(int, error) (time.Duration, bool)

func (o acquireRetryOpt) apply(cfg *config) {
	cfg.acquireRetry = o
}

// WithAcquireRetry sets the policy for retrying transport creation and hello
// failures. attempt counts failed attempts starting at one. Return false to
// stop, or true with a nonnegative delay before the next attempt. Without this
// option, acquisition failures are returned immediately. The policy may be
// called concurrently by different acquisitions and must return promptly.
// Cancellation and pool shutdown bypass the policy. RPCs are never retried.
// WithAcquireRetry panics if policy is nil; a negative retry delay also panics.
func WithAcquireRetry(policy func(attempt int, err error) (delay time.Duration, retry bool)) Option {
	if policy == nil {
		panic("netconf pool: nil acquisition retry policy")
	}
	return acquireRetryOpt(policy)
}

type idleTimeoutOpt time.Duration

func (o idleTimeoutOpt) apply(cfg *config) {
	cfg.idleTimeout = time.Duration(o)
}

// WithIdleTimeout closes sessions that remain unused for d after Release.
// Acquired sessions are never expired. Zero, the default, disables idle expiry.
// It panics if d is negative.
func WithIdleTimeout(d time.Duration) Option {
	if d < 0 {
		panic("netconf pool: negative idle timeout")
	}
	return idleTimeoutOpt(d)
}

type sessionOptionsOpt []netconf.SessionOption

func (o sessionOptionsOpt) apply(cfg *config) {
	cfg.sessionOptions = append(cfg.sessionOptions, o...)
}

// WithSessionOptions appends options used when constructing each NETCONF session.
func WithSessionOptions(opts ...netconf.SessionOption) Option {
	return sessionOptionsOpt(slices.Clone(opts))
}

// Pool holds sessions for one device and authentication context. It opens
// connections lazily and never retries an RPC. The zero value is not usable.
type Pool struct {
	cfg          config
	newTransport func(context.Context) (transport.Transport, error)
	ctx          context.Context
	cancel       context.CancelFunc
	slots        chan struct{}

	mu       sync.Mutex
	idle     []*pooledSession
	sessions map[*pooledSession]struct{}
	closed   bool
	opening  sync.WaitGroup

	shutdown func() *shutdown
}

type pooledSession struct {
	s        *netconf.Session
	shutdown func() *shutdown

	// Protected by Pool.mu.
	idleAt      time.Time
	idleTimer   *time.Timer
	idleVersion uint64
}

type shutdown struct {
	done   chan struct{}
	cancel context.CancelFunc
	err    error
}

func startShutdown(closeSession func(context.Context) error) *shutdown {
	ctx, cancel := context.WithCancel(context.Background())
	s := &shutdown{
		done:   make(chan struct{}),
		cancel: cancel,
	}
	go func() {
		defer cancel()
		s.err = closeSession(ctx)
		close(s.done)
	}()
	return s
}

func (e *pooledSession) close(ctx context.Context) error {
	s := e.shutdown()
	select {
	case <-s.done:
		return s.err
	case <-ctx.Done():
		s.cancel()
		<-s.done
		return ctx.Err()
	}
}

func (e *pooledSession) abort() {
	s := e.shutdown()
	s.cancel()
	<-s.done
}

// New creates a pool without opening a connection. It panics if newTransport
// is nil. The factory must honor context cancellation and return a fresh
// transport on each successful call. The pool owns the returned transport,
// including when the hello exchange fails.
func New(newTransport func(context.Context) (transport.Transport, error), opts ...Option) *Pool {
	if newTransport == nil {
		panic("netconf pool: nil transport factory")
	}
	cfg := config{
		maxSessions: 1,
	}
	for _, opt := range opts {
		opt.apply(&cfg)
	}
	ctx, cancel := context.WithCancel(context.Background())
	p := &Pool{
		cfg:          cfg,
		newTransport: newTransport,
		ctx:          ctx,
		cancel:       cancel,
		slots:        make(chan struct{}, cfg.maxSessions),
		sessions:     make(map[*pooledSession]struct{}),
	}
	p.shutdown = sync.OnceValue(p.startShutdown)
	return p
}

// Acquire reserves one session exclusively until Release or Close. It waits
// for capacity when the pool is full. ctx bounds waiting, dialing, hello, and
// retry delays. WithAcquireRetry controls retries of connection failures;
// canceling it after Acquire returns does not close the acquired session.
func (p *Pool) Acquire(ctx context.Context) (*Session, error) {
	select {
	case p.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-p.ctx.Done():
		return nil, ErrClosed
	}
	acquired := false
	defer func() {
		if !acquired {
			<-p.slots
		}
	}()
	e, err := p.acquireWithRetry(ctx)
	if err != nil {
		return nil, err
	}
	acquired = true
	return &Session{
		p: p,
		e: e,
	}, nil
}

func (p *Pool) acquireWithRetry(ctx context.Context) (*pooledSession, error) {
	for attempt := 1; ; attempt++ {
		e, err := p.acquire(ctx)
		if err == nil {
			return e, nil
		}
		if p.ctx.Err() != nil {
			return nil, ErrClosed
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if p.cfg.acquireRetry == nil {
			return nil, err
		}
		delay, retry := p.cfg.acquireRetry(attempt, err)
		if !retry {
			return nil, err
		}
		if delay < 0 {
			panic("netconf pool: negative acquisition retry delay")
		}
		timer := time.NewTimer(delay)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-p.ctx.Done():
			timer.Stop()
			return nil, ErrClosed
		}
	}
}

func (p *Pool) acquire(ctx context.Context) (*pooledSession, error) {
	for {
		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			return nil, ErrClosed
		}
		if err := ctx.Err(); err != nil {
			p.mu.Unlock()
			return nil, err
		}
		if n := len(p.idle); n > 0 {
			e := p.idle[n-1]
			p.idle[n-1] = nil
			p.idle = p.idle[:n-1]
			if e.idleTimer != nil {
				e.idleTimer.Stop()
				e.idleTimer = nil
			}
			expired := p.cfg.idleTimeout > 0 && time.Since(e.idleAt) >= p.cfg.idleTimeout
			p.mu.Unlock()
			select {
			case <-e.s.Done():
				expired = true
			default:
			}
			if expired {
				e.abort()
				p.remove(e)
				continue
			}
			return e, nil
		}
		p.opening.Add(1)
		p.mu.Unlock()
		break
	}
	defer p.opening.Done()

	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(p.ctx, cancel)
	defer stop()
	defer cancel()

	tr, err := p.newTransport(ctx)
	if err != nil {
		return nil, p.openError(ctx, err)
	}
	if tr == nil {
		return nil, errors.New("netconf pool: transport factory returned a nil transport")
	}
	s, err := netconf.NewSessionContext(ctx, tr, p.cfg.sessionOptions...)
	if err != nil {
		return nil, p.openError(ctx, err)
	}
	e := &pooledSession{
		s: s,
		shutdown: sync.OnceValue(func() *shutdown {
			return startShutdown(s.Close)
		}),
	}
	p.mu.Lock()
	if p.closed || ctx.Err() != nil {
		p.mu.Unlock()
		e.abort()
		return nil, p.openError(ctx, ctx.Err())
	}
	p.sessions[e] = struct{}{}
	p.mu.Unlock()
	return e, nil
}

func (p *Pool) openError(ctx context.Context, err error) error {
	if p.ctx.Err() != nil {
		return ErrClosed
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return fmt.Errorf("netconf pool: open session: %w", err)
}

func (p *Pool) remove(e *pooledSession) {
	p.mu.Lock()
	delete(p.sessions, e)
	p.mu.Unlock()
}

func (p *Pool) put(e *pooledSession, discard bool) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		<-p.slots
		return
	}
	select {
	case <-e.s.Done():
		discard = true
	default:
	}
	if discard {
		p.mu.Unlock()
		e.abort()
		p.remove(e)
	} else {
		e.idleAt = time.Now()
		if p.cfg.idleTimeout > 0 {
			e.idleVersion++
			version := e.idleVersion
			e.idleTimer = time.AfterFunc(p.cfg.idleTimeout, func() {
				p.expire(e, version)
			})
		}
		p.idle = append(p.idle, e)
		p.mu.Unlock()
	}
	<-p.slots
}

func (p *Pool) expire(e *pooledSession, version uint64) {
	// Reserve capacity until the expired session has actually closed.
	select {
	case p.slots <- struct{}{}:
	case <-p.ctx.Done():
		return
	}
	defer func() { <-p.slots }()
	p.mu.Lock()
	if p.closed || e.idleTimer == nil || e.idleVersion != version {
		p.mu.Unlock()
		return
	}
	e.idleTimer = nil
	i := slices.Index(p.idle, e)
	p.idle = slices.Delete(p.idle, i, i+1)
	p.mu.Unlock()
	e.abort()
	p.remove(e)
}

// Call acquires a session, performs one RPC, and releases the session after
// consuming its reply. Use Acquire for operations that depend on session state,
// such as a lock/edit/unlock sequence. Call never replays a failed RPC.
func (p *Pool) Call(ctx context.Context, op, reply any) error {
	s, err := p.Acquire(ctx)
	if err != nil {
		return err
	}
	defer s.Release()
	return s.Call(ctx, op, reply)
}

// Close stops acquisition and cancels pending connection attempts. It closes
// all sessions, including acquired sessions, using ctx for graceful shutdown.
// If ctx expires, their transports are closed immediately. The transport factory
// must honor cancellation; a late transport is closed rather than handed out.
func (p *Pool) Close(ctx context.Context) error {
	s := p.shutdown()
	select {
	case <-s.done:
		return s.err
	case <-ctx.Done():
		s.cancel()
		p.mu.Lock()
		sessions := make([]*pooledSession, 0, len(p.sessions))
		for e := range p.sessions {
			sessions = append(sessions, e)
		}
		p.mu.Unlock()
		for _, e := range sessions {
			e.abort()
		}
		return ctx.Err()
	}
}

func (p *Pool) startShutdown() *shutdown {
	p.mu.Lock()
	p.closed = true
	p.cancel()
	sessions := make([]*pooledSession, 0, len(p.sessions))
	for e := range p.sessions {
		sessions = append(sessions, e)
		if e.idleTimer != nil {
			e.idleTimer.Stop()
			e.idleTimer = nil
		}
	}
	p.idle = nil
	p.mu.Unlock()
	return startShutdown(func(ctx context.Context) error {
		errs := make([]error, len(sessions))
		var wg sync.WaitGroup
		for i, e := range sessions {
			wg.Go(func() {
				errs[i] = e.close(ctx)
				p.remove(e)
			})
		}
		wg.Wait()
		p.opening.Wait()
		return errors.Join(errs...)
	})
}

// Session is an exclusive acquisition of one NETCONF session. Release returns
// it to the pool; Close closes it permanently. A Session never reconnects.
// After Release or Close, Call and Do return ErrReleased.
type Session struct {
	p *Pool
	e *pooledSession

	mu       sync.Mutex
	active   int
	released bool
	discard  bool
}

// SessionID returns the NETCONF session ID assigned by the server.
// It remains available after Release or Close.
func (s *Session) SessionID() uint64 {
	return s.e.s.SessionID()
}

func (s *Session) begin() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.released {
		return ErrReleased
	}
	s.active++
	return nil
}

func (s *Session) end(err error) {
	s.mu.Lock()
	var rpcErrors netconf.RPCErrors
	if err != nil && !errors.As(err, &rpcErrors) {
		s.discard = true
	}
	s.active--
	put := s.released && s.active == 0
	discard := s.discard
	s.mu.Unlock()
	if put {
		s.p.put(s.e, discard)
	}
}

// Call sends one RPC on the acquired session. Transport, cancellation, and
// decoding errors cause the session to be discarded when released. NETCONF
// rpc-errors do not prevent reuse. No error causes an automatic RPC retry.
func (s *Session) Call(ctx context.Context, op, reply any) error {
	if err := s.begin(); err != nil {
		return err
	}
	err := s.e.s.Call(ctx, op, reply)
	s.end(err)
	return err
}

// Do sends one RPC and returns its raw reply. The caller must close the Message
// before releasing the session. It may use Message.Decode or its own XML parser.
// As with [netconf.Session.Do], canceling ctx before the reply is fully read
// or closed ends the session. Release then discards it.
func (s *Session) Do(ctx context.Context, rpc *netconf.RPC) (*netconf.Message, error) {
	if err := s.begin(); err != nil {
		return nil, err
	}
	msg, err := s.e.s.Do(ctx, rpc)
	s.end(err)
	return msg, err
}

// Release returns the session to the pool once any active Call or Do invocation
// has returned. All raw replies must already be closed. The caller is responsible
// for leaving no locks or other session state for the next user. Release is
// idempotent and does nothing after Close.
func (s *Session) Release() {
	s.mu.Lock()
	if s.released {
		s.mu.Unlock()
		return
	}
	s.released = true
	put := s.active == 0
	discard := s.discard
	s.mu.Unlock()
	if put {
		s.p.put(s.e, discard)
	}
}

// Close closes the underlying session instead of returning it for reuse. It
// also interrupts active calls when ctx expires. Close is a no-op after Release
// or an earlier Close.
func (s *Session) Close(ctx context.Context) error {
	s.mu.Lock()
	if s.released {
		s.mu.Unlock()
		return nil
	}
	s.released = true
	s.discard = true
	// Hold a reference until graceful shutdown finishes, even with active calls.
	s.active++
	s.mu.Unlock()
	err := s.e.close(ctx)
	s.end(err)
	return err
}
