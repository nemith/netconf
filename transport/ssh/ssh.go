package ssh

import (
	"context"
	"fmt"
	"io"
	"net"

	"golang.org/x/crypto/ssh"
	"nemith.io/netconf/transport"
)

// alias it to a private type so we can make it private when embedding
type framer = transport.Framer

// Transport implements RFC6242 for implementing NETCONF protocol over SSH.
type Transport struct {
	c    *ssh.Client
	sess *ssh.Session

	// set to true if the transport is managing the underlying ssh connection
	// and should close it when the transport is closed.  This is is set to true
	// when used with `Dial`.
	managedConn bool
	// For caller-owned clients, Close must interrupt reads locally.
	stdout *io.PipeReader

	*framer
}

// Dial will connect to a ssh server and issues a transport, it's used as a
// convenience function as essentially is the same as
//
//		c, err := ssh.Dial(network, addr, config)
//	 	if err != nil { /* ... handle error ... */ }
//	 	t, err := NewTransport(c)
//
// When the transport is closed the underlying connection is also closed.
// Canceling ctx after Dial succeeds does not close the connection.
func Dial(ctx context.Context, network, addr string, config *ssh.ClientConfig) (tr *Transport, err error) {
	d := net.Dialer{Timeout: config.Timeout}
	conn, err := d.DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}

	stop := context.AfterFunc(ctx, func() {
		_ = conn.Close()
	})
	defer func() {
		if !stop() && err == nil {
			tr = nil
			err = ctx.Err()
		}
	}()

	sshConn, chans, reqs, err := ssh.NewClientConn(conn, addr, config)
	if err != nil {
		// ssh.NewClientConn closes the underlying connection so no need to call conn.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}

	client := ssh.NewClient(sshConn, chans, reqs)

	t, err := newTransport(client, true)
	if err != nil {
		// Close the client to not leak it on transport failure.
		_ = client.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}

	return t, nil
}

// NewTransport will create a new ssh transport as defined in RFC6242 for use
// with netconf.  Unlike Dial, the underlying client will not be automatically
// closed when the transport is closed (however any sessions and subsystems
// are still closed).
func NewTransport(client *ssh.Client) (*Transport, error) {
	return newTransport(client, false)
}

func newTransport(client *ssh.Client, managed bool) (*Transport, error) {
	sess, err := client.NewSession()
	if err != nil {
		return nil, fmt.Errorf("failed to create ssh session: %w", err)
	}

	w, err := sess.StdinPipe()
	if err != nil {
		_ = sess.Close()
		return nil, fmt.Errorf("failed to create stdin pipe: %w", err)
	}

	r, err := sess.StdoutPipe()
	if err != nil {
		_ = sess.Close()
		return nil, fmt.Errorf("failed to create stdout pipe: %w", err)
	}

	stderr, err := sess.StderrPipe()
	if err != nil {
		_ = sess.Close()
		return nil, fmt.Errorf("failed to create stderr pipe: %w", err)
	}
	// Unread stderr would fill the flow-control window it shares with stdout.
	go func() { _, _ = io.Copy(io.Discard, stderr) }()

	const subsystem = "netconf"
	if err := sess.RequestSubsystem(subsystem); err != nil {
		_ = sess.Close()
		return nil, fmt.Errorf("failed to start netconf ssh subsytem: %w", err)
	}

	t := &Transport{
		c:           client,
		managedConn: managed,
		sess:        sess,
	}
	if !managed {
		// Session.Close sends SSH_MSG_CHANNEL_CLOSE, but a channel read
		// waits for the peer to respond. Give the framer a local read end
		// we can close without taking down the caller's other channels.
		pr, pw := io.Pipe()
		go func(src io.Reader) {
			_, err := io.Copy(pw, src)
			_ = pw.CloseWithError(err)
		}(r)
		t.stdout = pr
		r = pr
	}
	t.framer = transport.NewFramer(r, w)
	return t, nil
}

// Abort interrupts local reads without waiting for a blocked SSH write.
// On a caller-owned client, the channel close may remain pending until the
// connection recovers or the caller closes it.
func (t *Transport) Abort() {
	if t.managedConn {
		_ = t.c.Close()
		return
	}
	_ = t.stdout.Close()
	go func() { _ = t.sess.Close() }()
}

// Close interrupts local reads and closes the NETCONF channel. It closes the
// underlying SSH client only if the transport was created with [Dial].
// On a caller-owned client, Close waits for the channel close to be written.
func (t *Transport) Close() error {
	// Closing the connection also closes the channel. Don't send a channel
	// close first: it can wait forever behind a write the peer isn't reading.
	if t.managedConn {
		if err := t.c.Close(); err != nil {
			return fmt.Errorf("failed to close ssh connection: %w", err)
		}
		return nil
	}

	// Close the channel directly. Closing stdin first sends SSH EOF through
	// CloseWrite, which is not safe to call concurrently with an active write.
	// SSH permits channel close without a preceding EOF (RFC 4254 section 5.3).
	_ = t.stdout.Close()
	if err := t.sess.Close(); err != nil {
		return fmt.Errorf("failed to close ssh channel: %w", err)
	}
	return nil
}
