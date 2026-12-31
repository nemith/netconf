package netconf

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"nemith.io/netconf/transport"
)

const (
	NetconfNamespace      = "urn:ietf:params:xml:ns:netconf:base:1.0"
	NotificationNamespace = "urn:ietf:params:xml:ns:netconf:notification:1.0"
)

var (
	ErrClosed           = errors.New("closed connection")
	ErrHandshakeTimeout = errors.New("handshake timeout")

	// ErrMessageTooLarge is returned when the server sends more data than the
	// session is willing to buffer. The session is closed when this happens.
	ErrMessageTooLarge = errors.New("message too large")
)

// NotificationHandler is called when a notification message is received from
// the server. The handler is called asynchronously in its own goroutine.
// The Message contains the raw notification data and must be closed when done.
// The context is cancelled when the session closes or encounters an error.
//
// If the handler returns an error, it will be logged but will not terminate
// the session or stop future notifications from being delivered.
type NotifHandlerFunc func(ctx context.Context, msg *Message)

func (h NotifHandlerFunc) HandleNotification(ctx context.Context, msg *Message) {
	h(ctx, msg)
}

type NotifHandler interface {
	HandleNotification(ctx context.Context, msg *Message)
}

// DefaultHelloTimeout is the default timeout for the hello handshake.
const DefaultHelloTimeout = 30 * time.Second

// DefaultMaxReplySize is the default limit in bytes for a reply read by
// [Session.Call].
const DefaultMaxReplySize = 128 << 20

type sessionConfig struct {
	clientCaps   []string
	logger       *slog.Logger
	notifHandler NotifHandler
	helloTimeout time.Duration
	maxReplySize int64
}

type SessionOption interface {
	apply(*sessionConfig)
}

type capabilityOpt []string

func (o capabilityOpt) apply(cfg *sessionConfig) {
	cfg.clientCaps = []string(o)
}

func WithCapability(capabilities ...string) SessionOption {
	return capabilityOpt(capabilities)
}

type loggerOpt struct {
	logger *slog.Logger
}

func (o loggerOpt) apply(cfg *sessionConfig) {
	cfg.logger = o.logger
}

// WithLogger sets a custom slog.Logger for the session.
// If not provided, slog.Default() will be used.
// To disable logging, pass slog.New(slog.NewTextHandler(io.Discard, nil)).
func WithLogger(logger *slog.Logger) SessionOption {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return loggerOpt{logger: logger}
}

type notifHandlerOpt struct {
	handler NotifHandler
}

func (o notifHandlerOpt) apply(cfg *sessionConfig) {
	cfg.notifHandler = o.handler
}

// WithNotifiHandler sets a handler for notifications received from the
// server. The handler will be called asynchronously for each notification.
// See NotifiHandler documentation for details on error handling and
// context cancellation.
func WithNotifHandler(handler NotifHandler) SessionOption {
	return notifHandlerOpt{handler: handler}
}

// WithNotifHandlerFunc allows passing in a function for notification handler instead
// of a implementation of NotifHandler.
func WithNotifHandlerFunc(handlerFunc func(context.Context, *Message)) SessionOption {
	return notifHandlerOpt{handler: NotifHandlerFunc(handlerFunc)}
}

type helloTimeoutOpt time.Duration

func (o helloTimeoutOpt) apply(cfg *sessionConfig) {
	cfg.helloTimeout = time.Duration(o)
}

// WithHelloTimeout sets the timeout for the hello handshake exchange.
// If not set, DefaultHelloTimeout (30 seconds) is used.
// Set to 0 to disable the timeout (not recommended).
func WithHelloTimeout(d time.Duration) SessionOption {
	return helloTimeoutOpt(d)
}

type maxReplySizeOpt int64

func (o maxReplySizeOpt) apply(cfg *sessionConfig) {
	cfg.maxReplySize = int64(o)
}

// WithMaxReplySize limits the size in bytes of a reply read by [Session.Call].
// If not set, [DefaultMaxReplySize] (128 MiB) is used. A larger reply fails with
// [ErrMessageTooLarge] and closes the session. Zero or a negative value removes
// the limit (not recommended).
//
// Decoding can use several times the size of the reply in memory, so allow for
// that when choosing a limit.
//
// The limit only applies to Call, which reads the whole reply for you. It does
// not apply to [Session.Do], [Message.Decode] or notifications. See
// [Session.Do] for how to limit those reads yourself.
func WithMaxReplySize(n int64) SessionOption {
	return maxReplySizeOpt(n)
}

// Caller sends an operation, checks the reply for NETCONF errors, and decodes
// the response. It is implemented by [Session], pool.Pool, and pool.Session.
type Caller interface {
	Call(ctx context.Context, op, reply any) error
}

// Session is represents a netconf session to a one given device.
type Session struct {
	tr           transport.Transport
	sessionID    uint64
	seq          atomic.Uint64
	helloTimeout time.Duration
	maxReplySize int64

	clientCaps CapabilitySet
	serverCaps CapabilitySet

	mu   sync.Mutex
	reqs map[string]*pendingResp

	// outQ serializes outbound messages since the transport
	// only allows one active writer at a time. It is never closed;
	// closing signals both senders and the send loop to stop.
	outQ chan *writeReq

	// shutdown publishes the first terminal error before closing the channel.
	closing      chan struct{}
	shutdownOnce sync.Once
	terminalErr  error

	// sendDone is closed when sendLoop exits
	sendDone chan struct{}

	// closeOnce ensures Close() logic only runs once
	closeOnce sync.Once

	// Transport cleanup runs once, independently of the graceful close exchange.
	trOnce sync.Once
	trErr  error
	trDone chan struct{}

	notifHandler NotifHandler
	notifCtx     context.Context
	notifCancel  context.CancelFunc

	logger *slog.Logger
}

func newSession(transport transport.Transport, opts ...SessionOption) *Session {
	cfg := sessionConfig{
		clientCaps:   DefaultCapabilities,
		logger:       slog.Default(),
		helloTimeout: DefaultHelloTimeout,
		maxReplySize: DefaultMaxReplySize,
	}

	for _, opt := range opts {
		opt.apply(&cfg)
	}

	if cfg.maxReplySize <= 0 {
		cfg.maxReplySize = math.MaxInt64
	}

	notifCtx, notifCancel := context.WithCancel(context.Background())

	return &Session{
		tr:           transport,
		trDone:       make(chan struct{}),
		clientCaps:   NewCapabilitySet(cfg.clientCaps...),
		reqs:         make(map[string]*pendingResp),
		outQ:         make(chan *writeReq),
		closing:      make(chan struct{}),
		sendDone:     make(chan struct{}),
		notifHandler: cfg.notifHandler,
		notifCtx:     notifCtx,
		notifCancel:  notifCancel,
		logger:       cfg.logger,
		helloTimeout: cfg.helloTimeout,
		maxReplySize: cfg.maxReplySize,
	}
}

// NewSession will create a new Session with the given transport and open it with the
// necessary hello messages.
func NewSession(transport transport.Transport, opts ...SessionOption) (*Session, error) {
	return NewSessionContext(context.Background(), transport, opts...)
}

// NewSessionContext creates a session and exchanges hello messages. The context
// bounds the handshake, not the lifetime of the resulting session. The session
// owns transport and closes it if the handshake fails.
func NewSessionContext(ctx context.Context, transport transport.Transport, opts ...SessionOption) (*Session, error) {
	s := newSession(transport, opts...)

	if s.helloTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeoutCause(ctx, s.helloTimeout, ErrHandshakeTimeout)
		defer cancel()
	}

	err := ctx.Err()
	if err == nil {
		err = s.handshake(ctx)
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		if closeErr := s.closeTransport(ctx); closeErr != nil {
			s.logger.Warn("failed to close transport after handshake error", "error", closeErr)
		}
		return nil, err
	}

	go s.sendLoop()
	go s.recvLoop()
	return s, nil
}

// Done is closed when the session stops accepting requests.
func (s *Session) Done() <-chan struct{} {
	return s.closing
}

// Err returns nil while the session accepts requests. Once it stops, Err
// returns the first terminal error, or [ErrClosed] after a normal close.
func (s *Session) Err() error {
	select {
	case <-s.closing:
		return s.terminalErr
	default:
		return nil
	}
}

func (s *Session) shutdown(err error) {
	s.shutdownOnce.Do(func() {
		if err == nil {
			err = ErrClosed
		}
		s.terminalErr = err
		close(s.closing)
		s.notifCancel()
	})
}

// handshake exchanges handshake messages and reports if there are any errors.
func (s *Session) handshake(ctx context.Context) error {
	// If context times out or is cancelled, close the transport to unblock
	// any pending read/write operations.
	stop := context.AfterFunc(ctx, s.abortTransport)
	defer stop()

	clientMsg := Hello{
		Capabilities: slices.Collect(s.clientCaps.All()),
	}

	// Handshake happens before sendLoop starts, so we write directly
	w, err := s.tr.MsgWriter()
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("hello handshake: %w", ctx.Err())
		}
		return fmt.Errorf("failed to get hello message writer: %w", err)
	}

	if err := xml.NewEncoder(w).Encode(&clientMsg); err != nil {
		_ = w.Close()
		if ctx.Err() != nil {
			return fmt.Errorf("hello handshake: %w", ctx.Err())
		}
		return fmt.Errorf("failed to write hello message: %w", err)
	}

	if err := w.Close(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("hello handshake: %w", ctx.Err())
		}
		return fmt.Errorf("failed to close hello message writer: %w", err)
	}

	r, err := s.tr.MsgReader()
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("hello handshake: %w", ctx.Err())
		}
		return fmt.Errorf("failed to get hello message reader: %w", err)
	}
	defer func() {
		_ = r.Close()
	}()

	// Large enough for devices that advertise thousands of YANG modules.
	const maxHelloSize = 4 << 20
	hello := &limitReader{r: r, left: maxHelloSize}
	var serverMsg Hello
	err = xml.NewDecoder(hello).Decode(&serverMsg)

	// The parser stops at the end of the root element or at a syntax error.
	// Read the rest here because Close would do so without a limit.
	if _, drainErr := io.Copy(io.Discard, hello); errors.Is(drainErr, ErrMessageTooLarge) {
		s.abortTransport()
		err = drainErr
	}
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("hello handshake: %w", ctx.Err())
		}
		return fmt.Errorf("failed to read server hello message: %w", err)
	}

	if serverMsg.SessionID == 0 {
		return fmt.Errorf("server did not return a session-id")
	}

	if len(serverMsg.Capabilities) == 0 {
		return fmt.Errorf("server did not return any capabilities")
	}

	s.serverCaps = NewCapabilitySet(serverMsg.Capabilities...)
	s.sessionID = serverMsg.SessionID

	// upgrade the transport if we are on a larger version and the transport
	// supports it.
	if s.serverCaps.Has(CapNetConf11) && s.clientCaps.Has(CapNetConf11) {
		if upgrader, ok := s.tr.(interface{ Upgrade() }); ok {
			upgrader.Upgrade()
		}
	}

	return nil
}

// SessionID returns the current session ID exchanged in the hello messages.
// Will return 0 if there is no session ID.
func (s *Session) SessionID() uint64 {
	return s.sessionID
}

// ClientCapabilities returns the capabilities sent in the client hello.
func (s *Session) ClientCapabilities() *CapabilitySet {
	return &s.clientCaps
}

// ServerCapabilities returns the capabilities advertised in the server hello.
func (s *Session) ServerCapabilities() *CapabilitySet {
	return &s.serverCaps
}

// startElement will walk though a xml.Decode until it finds a start element
// and returns it.
func startElement(d *xml.Decoder) (*xml.StartElement, error) {
	for {
		tok, err := d.Token()
		if err != nil {
			return nil, err
		}

		if start, ok := tok.(xml.StartElement); ok {
			return &start, nil
		}
	}
}

type pendingResp struct {
	msg  chan *Message
	done chan struct{} // closed when Do returns, even if the send failed
}

// writeReq represents a queued write request
type writeReq struct {
	writeFn func(io.Writer) error
	done    chan error
	ctx     context.Context
}

type msgReader struct {
	io.Reader
	closer io.Closer

	done chan struct{}
	once sync.Once

	mu       sync.Mutex // serializes reads and the final drain
	closeErr error
	eof      bool // the caller has read the complete message

	// Only RPC replies have a request context and a session to abort.
	session *Session
	ctx     context.Context
	stop    func() bool
}

func (s *Session) finishTransportClose() {
	s.trErr = s.tr.Close()
	close(s.trDone)
}

func (s *Session) startTransportClose() {
	s.trOnce.Do(func() { go s.finishTransportClose() })
}

func (s *Session) abortTransport() {
	s.trOnce.Do(func() {
		if tr, ok := s.tr.(interface{ Abort() }); ok {
			tr.Abort()
			close(s.trDone)
			return
		}
		s.finishTransportClose()
	})
}

// closeTransport returns any available cleanup error. The caller reports
// cancellation separately, even if cleanup also failed.
func (s *Session) closeTransport(ctx context.Context) error {
	if ctx.Err() != nil {
		// Cancellation may win before the AfterFunc callback runs.
		s.abortTransport()
	} else {
		// If cancellation interrupts a graceful close already in progress,
		// let that close finish without starting a second one.
		s.startTransportClose()
		select {
		case <-s.trDone:
			return s.trErr
		case <-ctx.Done():
		}
	}
	select {
	case <-s.trDone:
		return s.trErr
	default:
		return nil
	}
}

func (s *Session) abort(err error) {
	s.shutdown(err)
	s.abortTransport()
}

func (r *msgReader) watch(ctx context.Context, s *Session) {
	r.session = s
	if ctx.Done() == nil {
		return
	}
	// The callback can run immediately. Publish stop before it can drain
	// the reader and release the receive loop.
	r.mu.Lock()
	r.ctx = ctx
	r.stop = context.AfterFunc(ctx, func() {
		s.abort(ctx.Err())
		_ = r.Close()
	})
	r.mu.Unlock()
}

func (r *msgReader) Read(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Reader == nil {
		if r.closeErr != nil {
			return 0, r.closeErr
		}
		if r.eof {
			return 0, io.EOF
		}
		// EOF here would make a partially read message look complete.
		return 0, transport.ErrInvalidIO
	}
	n, err := r.Reader.Read(p)
	if r.stop != nil {
		if err == io.EOF && r.stop() {
			r.stop = nil
			r.ctx = nil
		} else if ctxErr := r.ctx.Err(); ctxErr != nil {
			return n, ctxErr
		}
	}
	if err == io.EOF {
		r.eof = true
	}
	return n, err
}

func (r *msgReader) Close() error {
	r.once.Do(func() {
		interrupted := !r.mu.TryLock()
		if interrupted {
			// A blocked Read owns the framer. Interrupt the transport
			// before waiting for exclusive access to drain it.
			if r.session != nil {
				r.session.abortTransport()
			}
			r.mu.Lock()
		}
		defer r.mu.Unlock()
		r.closeErr = r.closer.Close()
		if r.stop != nil && !r.stop() {
			// Cancellation won, but the callback may not yet have marked
			// the session unusable. Do so before returning it to a pool.
			r.closeErr = r.ctx.Err()
			r.session.shutdown(r.closeErr)
		} else if interrupted && r.session != nil {
			r.session.shutdown(ErrClosed)
		}
		r.Reader = nil
		r.session = nil
		r.ctx = nil
		r.stop = nil
		close(r.done)
	})
	return r.closeErr
}

// queueSend queues a message for writing and waits for completion.
// Returns an error if the write fails or context is cancelled.
func (s *Session) queueSend(ctx context.Context, marshal func(io.Writer) error) error {
	// Check if we're closed before attempting to send
	select {
	case <-s.closing:
		return ErrClosed
	default:
	}

	done := make(chan error, 1)
	req := &writeReq{
		writeFn: marshal,
		done:    done,
		ctx:     ctx,
	}

	select {
	case s.outQ <- req:
		// Successfully queued, wait for result
		select {
		case err := <-done:
			return err
		case <-s.closing:
			return ErrClosed
		case <-ctx.Done():
			return ctx.Err()
		}
	case <-s.closing:
		// Session is closing, stop accepting sends
		return ErrClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

// sendMsg writes a message to the transport. Only one write is allowed at a time.
// This method assumes it has exclusive access to MsgWriter().
func (s *Session) sendMsg(marshal func(io.Writer) error) (err error) {
	w, err := s.tr.MsgWriter()
	if err != nil {
		return fmt.Errorf("failed to get message writer: %w", err)
	}
	defer func() {
		if closeErr := w.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("failed to flush message: %w", closeErr)
		}
	}()

	return marshal(w)
}

// sendLoop processes the outbound write queue, ensuring only one message
// is written to the transport at a time.
func (s *Session) sendLoop() {
	defer close(s.sendDone)

	for {
		var outMsg *writeReq
		select {
		case <-s.closing:
			return
		case outMsg = <-s.outQ:
		}

		// Shutdown and a queued send can both be ready. Reject the request
		// if shutdown won the race before starting the write.
		select {
		case <-s.closing:
			outMsg.done <- ErrClosed
			return
		case <-outMsg.ctx.Done():
			outMsg.done <- outMsg.ctx.Err()
			continue
		default:
		}

		// Send the message and report result
		outMsg.done <- s.sendMsg(outMsg.writeFn)
	}
}

// recvLoop is the main receive loop.  It runs concurrently to be able to handle
// interleaved messages (like notifications).
func (s *Session) recvLoop() {
	// buffer used to "peel" into the message enough to read the first element
	// (i.e <rpc-reply> or <notification>)
	buf := make([]byte, 4096)
	var err error
	for err == nil {
		err = s.recvMsg(buf)
	}
	if s.Err() == nil {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		} else {
			s.logger.Error("failed to receive message", "error", err)
		}
		s.logger.Warn("connection closed unexpectedly")
	}
	s.shutdown(err)
	s.startTransportClose()
}

func getMessageID(attrs []xml.Attr) string {
	for _, attr := range attrs {
		if attr.Name.Space == "" && attr.Name.Local == "message-id" {
			return attr.Value
		}
	}
	return ""
}

type sessionReader struct {
	r      io.Reader
	buf    []byte
	offset int
	err    error
	replay bool

	// maxReplySize keeps envelope reads from waiting for more data than
	// Session.Call accepts. It doesn't limit the message. Zero means no limit.
	maxReplySize int64
}

func (r *sessionReader) readEnvelope() (*xml.StartElement, error) {
	start, err := startElement(xml.NewDecoder(r))
	r.offset = 0
	r.replay = true
	return start, err
}

func (r *sessionReader) fill() error {
	if r.offset < len(r.buf) {
		return nil
	}
	// Preserve a read error until all bytes returned alongside it are used.
	if r.err != nil {
		return r.err
	}
	if r.replay {
		r.buf = r.buf[:0]
		r.offset = 0
	}
	r.buf = slices.Grow(r.buf, 1)
	free := r.buf[len(r.buf):cap(r.buf)]
	if !r.replay {
		// Everything before the end of the first start tag has to be kept.
		const maxEnvelopeSize = 64 << 10
		if len(r.buf) >= maxEnvelopeSize {
			return ErrMessageTooLarge
		}
		free = free[:min(len(free), maxEnvelopeSize-len(r.buf))]

		// A transport may block until it fills the slice. Stop one byte past
		// the reply limit so Call can reject the reply. If the start tag is
		// longer than that, go on one byte at a time to stop right at its end.
		if r.maxReplySize > 0 {
			left := max(r.maxReplySize-int64(len(r.buf)), 0)
			if left < int64(len(free)) {
				free = free[:left+1]
			}
		}
	}
	// Borrowed from bufio.Reader.fill: limit consecutive empty reads.
	const maxConsecutiveEmptyReads = 100
	for range maxConsecutiveEmptyReads {
		n, err := r.r.Read(free)
		r.buf = r.buf[:len(r.buf)+n]
		r.err = err
		if n > 0 || err != nil {
			if n > 0 {
				return nil
			}
			return err
		}
	}
	return io.ErrNoProgress
}

func (r *sessionReader) ReadByte() (byte, error) {
	if r.offset == len(r.buf) {
		if err := r.fill(); err != nil {
			return 0, err
		}
	}
	b := r.buf[r.offset]
	r.offset++
	return b, nil
}

func (r *sessionReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if r.replay && r.offset == len(r.buf) {
		if r.err != nil {
			return 0, r.err
		}
		n, err := r.r.Read(p)
		r.err = err
		return n, err
	}
	if err := r.fill(); err != nil {
		return 0, err
	}
	n := copy(p, r.buf[r.offset:])
	r.offset += n
	return n, nil
}

func (s *Session) recvMsg(buf []byte) (err error) {
	r, err := s.tr.MsgReader()
	if err != nil {
		return err
	}
	reader := &sessionReader{r: r, buf: buf[:0], maxReplySize: s.maxReplySize}
	msg := &msgReader{Reader: reader, closer: r, done: make(chan struct{})}
	defer func() {
		// Close is idempotent even if the transport reader's Close isn't.
		// Preserve a body read failure over any subsequent drain failure.
		closeErr := msg.Close()
		if closeErr != nil && s.Err() == nil {
			s.logger.Warn("failed to close message reader", "error", closeErr)
		}
		if err == nil {
			if reader.err != nil && !errors.Is(reader.err, io.EOF) {
				err = reader.err
			} else if !errors.Is(closeErr, io.EOF) {
				err = closeErr
			}
		}
	}()

	// A bad message ends the session, so don't let Close wait for the rest of
	// it. If reading has already ended there is nothing to wait for.
	abortUnread := func() {
		if reader.err == nil {
			s.abortTransport()
		}
	}

	startElem, err := reader.readEnvelope()
	if err != nil {
		abortUnread()
		return fmt.Errorf("failed to parse message start: %w", err)
	}

	switch startElem.Name {
	case xml.Name{Space: NetconfNamespace, Local: "rpc-reply"}:
		msgID := getMessageID(startElem.Attr)
		if msgID == "" {
			s.logger.Warn("rpc-reply missing message-id")
			return nil // Continue loop
		}

		// Do keeps the ID reserved until it accepts the reply or gives up.
		s.mu.Lock()
		req, ok := s.reqs[msgID]
		s.mu.Unlock()

		if !ok {
			s.logger.Warn("unexpected rpc-reply", "message-id", msgID, "note", "possible timeout")
			return nil // Continue loop
		}

		select {
		case req.msg <- &Message{
			reader:     msg,
			messageID:  &msgID,
			Attributes: startElem.Attr,
		}:
			<-msg.done
			return nil

		case <-req.done:
			return nil
		case <-s.closing:
			return ErrClosed
		}

	case xml.Name{Space: NotificationNamespace, Local: "notification"}:
		if s.notifHandler == nil {
			s.logger.Warn("received notification but no handler configured")
			return nil
		}

		go s.handleNotification(msg, startElem.Attr)
		<-msg.done
		return nil

	default:
		abortUnread()
		return fmt.Errorf("netconf: unknown message type: %s", startElem.Name.Local)
	}
}

// handleNotification invokes the notification handler asynchronously.
// It ensures the message is properly closed and logs any errors from the handler.
func (s *Session) handleNotification(reader *msgReader, attrs []xml.Attr) {
	msg := &Message{
		reader:     reader,
		Attributes: attrs,
	}

	s.notifHandler.HandleNotification(s.notifCtx, msg)

	// Ensure the message is closed even if handler didn't close it
	if err := msg.Close(); err != nil && !errors.Is(err, io.EOF) {
		s.logger.Warn("failed to close notification message", "error", err)
	}
}

func (s *Session) nextMessageID() string {
	return strconv.FormatUint(s.seq.Add(1), 10)
}

// Prepare will prepare the given rpc by assigning it a message-id if it
// doesn't have one already.
func (s *Session) Prepare(rpc *RPC) *RPC {
	if rpc.MessageID == "" {
		rpc = rpc.Clone()
		rpc.MessageID = s.nextMessageID()
	}

	return rpc
}

// Do sends rpc and returns the reply as a stream. Call [Message.Close] when
// you're done reading. [Message.Decode] closes the message for you. Unless you
// need the stream, use [Session.Call] instead.
//
// Keep ctx active until you finish reading or close the reply. Canceling
// it before then closes the entire session, including other pending RPCs.
//
// Do does not limit the size of the reply. If you don't trust the server, use
// [io.LimitReader] and give ctx a deadline. To give up on a reply early, cancel
// ctx before calling Close, which otherwise reads the rest of the reply.
func (s *Session) Do(ctx context.Context, rpc *RPC) (*Message, error) {
	rpc = s.Prepare(rpc)

	s.mu.Lock()
	_, ok := s.reqs[rpc.MessageID]
	if ok {
		s.mu.Unlock()
		return nil, fmt.Errorf("rpc with message-id %q is already pending", rpc.MessageID)
	}

	req := &pendingResp{
		msg:  make(chan *Message),
		done: make(chan struct{}),
	}
	s.reqs[rpc.MessageID] = req
	s.mu.Unlock()

	// An early reply may already be waiting for delivery when queueSend fails.
	defer func() {
		s.mu.Lock()
		delete(s.reqs, rpc.MessageID)
		s.mu.Unlock()
		close(req.done)
	}()

	// Send through the queue - marshal function avoids buffer allocation
	if err := s.queueSend(ctx, func(w io.Writer) error {
		return xml.NewEncoder(w).Encode(rpc)
	}); err != nil {
		return nil, err
	}

	// Wait for the response
	select {
	case resp := <-req.msg:
		resp.reader.watch(ctx, s)
		return resp, nil
	case <-s.closing:
		return nil, ErrClosed
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Exec calls [Session.Call].
//
// Deprecated: Use [Session.Call] instead.
//
//go:fix inline
func (s *Session) Exec(ctx context.Context, op any, reply any) error {
	return s.Call(ctx, op, reply)
}

// limitReader fails with ErrMessageTooLarge once more than left bytes are read.
// Like all its errors, that one is sticky.
//
// io.LimitReader doesn't work here because it reports the limit as io.EOF. An
// oversized message would then look like one that ended there: a syntax error
// if cut inside the root element, or a complete reply if cut after it. The
// caller has to know the difference because more data may still be coming, so
// the transport must be aborted instead of drained.
type limitReader struct {
	r    io.Reader
	left int64
	err  error
}

func (l *limitReader) Read(p []byte) (int, error) {
	if l.err != nil || len(p) == 0 {
		return 0, l.err
	}
	// Ask for one byte past the limit to tell an exact fit from an overrun.
	if int64(len(p))-1 > l.left {
		p = p[:l.left+1]
	}
	n, err := l.r.Read(p)
	if int64(n) > l.left {
		n, err = int(l.left), ErrMessageTooLarge
	}
	l.left -= int64(n)
	l.err = err
	return n, err
}

// chunkBuffer is a FIFO buffer for large replies. Unlike bytes.Buffer it never
// copies its contents to grow, and it frees memory as it is read.
type chunkBuffer struct {
	chunks [][]byte
	offset int // read position in chunks[0]
}

func (b *chunkBuffer) Write(p []byte) (int, error) {
	const (
		minChunk = 4 << 10
		maxChunk = 1 << 20
	)
	written := len(p)
	for len(p) > 0 {
		last := len(b.chunks) - 1
		if last < 0 || len(b.chunks[last]) == cap(b.chunks[last]) {
			size := minChunk
			if last >= 0 {
				size = min(2*cap(b.chunks[last]), maxChunk)
			}
			b.chunks = append(b.chunks, make([]byte, 0, size))
			last++
		}
		chunk := b.chunks[last]
		n := min(len(p), cap(chunk)-len(chunk))
		b.chunks[last] = append(chunk, p[:n]...)
		p = p[n:]
	}
	return written, nil
}

func (b *chunkBuffer) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(b.chunks) == 0 {
		return 0, io.EOF
	}
	n := copy(p, b.chunks[0][b.offset:])
	b.offset += n
	if b.offset == len(b.chunks[0]) {
		b.chunks[0] = nil
		b.chunks = b.chunks[1:]
		b.offset = 0
	}
	return n, nil
}

// Call sends an RPC with op as its body, checks the reply for NETCONF errors,
// and decodes it into reply. A non-nil reply must be a pointer representing the
// full <rpc-reply> structure. If reply is nil, Call still checks for errors.
// Call consumes and closes the reply before returning. If ctx is canceled
// while reading the reply body, Call closes the session to interrupt the read.
//
// A reply larger than the limit set by [WithMaxReplySize] fails with
// [ErrMessageTooLarge] and closes the session.
func (s *Session) Call(ctx context.Context, op any, reply any) error {
	return s.call(ctx, op, reply, false)
}

func (s *Session) call(ctx context.Context, op, reply any, closing bool) error {
	rpc := NewRPC(op)
	msg, err := s.Do(ctx, rpc)
	if err != nil {
		return err
	}

	body := &limitReader{r: msg, left: s.maxReplySize}
	rpcReply, finish, parseErr := readReply(body, reply)

	// The parser stops at the end of the root element or at a syntax error.
	// Read the rest to find out whether the whole message arrived.
	_, err = io.Copy(io.Discard, body)
	if errors.Is(err, ErrMessageTooLarge) {
		// Closing the message would wait for the rest of it.
		s.abort(ErrMessageTooLarge)
		_ = msg.Close()
		return fmt.Errorf("reply exceeds the %d bytes set by WithMaxReplySize: %w", s.maxReplySize, err)
	}
	if err != nil {
		err = fmt.Errorf("failed to read reply: %w", err)
	}
	// Release the receive loop only after recording a successful close.
	// The server can disconnect as soon as it sends the close-session reply.
	if closing && err == nil && parseErr == nil && rpcReply.Err() == nil {
		s.shutdown(ErrClosed)
	}
	if closeErr := msg.Close(); closeErr != nil {
		if errors.Is(closeErr, ctx.Err()) {
			return ctx.Err()
		}
		if !errors.Is(err, closeErr) {
			err = errors.Join(err, fmt.Errorf("failed to close reply: %w", closeErr))
		}
	}
	if err != nil {
		return err
	}

	if parseErr != nil {
		return fmt.Errorf("failed to parse rpc-reply: %w", parseErr)
	}
	if err := rpcReply.Err(); err != nil {
		return err
	}

	if finish != nil {
		if err := finish(); err != nil {
			return fmt.Errorf("failed to decode response: %w", err)
		}
	}
	return nil
}

// readReply stages built-in replies in a single XML pass. Only publish
// the result after the entire message and all rpc-errors have been checked.
// Custom decoders may have side effects, so defer them until then too.
func readReply(body io.Reader, reply any) (RPCReply, func() error, error) {
	switch dst := reply.(type) {
	case nil:
		var r RPCReply
		err := decodeMessage(body, &r)
		return r, nil, err
	case *RPCReply:
		if dst != nil {
			var r RPCReply
			err := decodeMessage(body, &r)
			return r, func() error { *dst = r; return nil }, err
		}
	case *OKReply:
		if dst != nil {
			var r OKReply
			err := decodeMessage(body, &r)
			return r.RPCReply, func() error { *dst = r; return nil }, err
		}
	case *RawXML:
		if dst != nil {
			var r struct {
				RPCReply
				XML []byte `xml:",innerxml"`
			}
			err := decodeMessage(body, &r)
			return r.RPCReply, func() error { *dst = r.XML; return nil }, err
		}
	}
	var raw chunkBuffer
	var r RPCReply
	err := decodeMessage(io.TeeReader(body, &raw), &r)
	return r, func() error { return decodeMessage(&raw, reply) }, err
}

// Close will gracefully close the sessions first by sending a `close-session`
// operation to the remote and then closing the underlying transport.
// Errors from the close exchange and transport cleanup are returned together.
// Cancellation of ctx interrupts the graceful close exchange by closing the
// transport and is reported in the returned error. If ctx has no deadline, Close
// gives up on the exchange after 30 seconds.
func (s *Session) Close(ctx context.Context) error {
	var closeErr error

	s.closeOnce.Do(func() {
		if _, ok := ctx.Deadline(); !ok {
			const closeTimeout = 30 * time.Second
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, closeTimeout)
			defer cancel()
		}

		// Draining the close reply can block on transport I/O. Close the
		// transport on cancellation so the context also bounds that drain.
		stop := context.AfterFunc(ctx, func() { s.abort(ctx.Err()) })
		defer stop()

		// Cancel notification context to signal handlers to stop
		s.notifCancel()

		type closeSession struct {
			XMLName xml.Name `xml:"close-session"`
		}

		// Attempt graceful shutdown before closing the underlying transport.
		closeErr = s.call(ctx, &closeSession{}, nil, true)

		// Stop senders and the send loop without closing outQ, which may
		// still have concurrent senders in queueSend's select.
		s.shutdown(closeErr)

		// Wait for sendLoop to exit
		select {
		case <-s.sendDone:
			// sendLoop finished cleanly
		case <-ctx.Done():
			// Context expired - close transport immediately
			s.logger.Warn("close context expired before sendLoop finished", "error", ctx.Err())
		}

		// Close the connection and ignore errors if the remote side hung up first.
		if err := s.closeTransport(ctx); err != nil &&
			!errors.Is(err, net.ErrClosed) &&
			!errors.Is(err, io.EOF) &&
			!errors.Is(err, syscall.EPIPE) {
			closeErr = errors.Join(closeErr, err)
		}
		if err := ctx.Err(); err != nil && !errors.Is(closeErr, err) {
			closeErr = errors.Join(err, closeErr)
		}
	})

	return closeErr
}

// Deprecated: Use [Session.ClientCapabilities] instead.
//
//go:fix inline
func (s *Session) ClientCaps() *CapabilitySet { return s.ClientCapabilities() }

// Deprecated: Use [Session.ServerCapabilities] instead.
//
//go:fix inline
func (s *Session) ServerCaps() *CapabilitySet { return s.ServerCapabilities() }
