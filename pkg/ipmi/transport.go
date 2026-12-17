package ipmi

import (
	"context"
	"errors"
	"fmt"
	"net"
	"syscall"
	"time"
)

// maxDatagram comfortably exceeds any IPMI LAN datagram; anything bigger is
// truncated by the kernel, fails to parse and is dropped.
const maxDatagram = 4096

// aLongTimeAgo is a read deadline in the past, used to abort a blocked Read.
var aLongTimeAgo = time.Unix(1, 0)

// transport runs request/response exchanges over a connected UDP socket.
// It is not safe for concurrent use: the Session serialises exchanges.
type transport struct {
	conn     net.Conn
	timeout  time.Duration // per attempt
	attempts int
	buf      []byte
}

func newTransport(conn net.Conn, timeout time.Duration, attempts int) *transport {
	return &transport{conn: conn, timeout: timeout, attempts: attempts, buf: make([]byte, maxDatagram)}
}

// exchange sends a request and waits for the datagram that answers it.
//
// build is called once per attempt, so in-session retransmissions get a new
// session sequence number (BMCs drop replayed sequence numbers). match is
// called with every received datagram — it aliases the receive buffer, so
// match must copy what it keeps — and returns true when the datagram is the
// authentic answer. Anything else is ignored until the attempt times out.
func (t *transport) exchange(ctx context.Context, step string, attempts int,
	build func() ([]byte, error), match func([]byte) bool) error {
	if err := ctx.Err(); err != nil {
		return ctxError(step, err)
	}
	// A blocked Read does not watch ctx: cancellation moves the read
	// deadline into the past to wake it up.
	fired := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		_ = t.conn.SetReadDeadline(aLongTimeAgo)
		close(fired)
	})
	defer func() {
		if !stop() {
			<-fired // never leave a pending deadline change behind for the next exchange
		}
	}()

	refused := false
	for range attempts {
		if err := ctx.Err(); err != nil {
			return ctxError(step, err)
		}
		// The read deadline can fire a hair before ctx reports its own
		// expiry: do not retransmit past the context deadline.
		if d, ok := ctx.Deadline(); ok && !time.Now().Before(d) {
			return ctxError(step, context.DeadlineExceeded)
		}
		pkt, err := build()
		if err != nil {
			return err
		}
		if err := t.send(pkt); err != nil {
			if !isRefused(err) {
				return fmt.Errorf("ipmi: %s: send: %w", step, netError(err))
			}
			refused = true // a stale ICMP error from an earlier datagram: keep listening
		}
		deadline := time.Now().Add(t.timeout)
		if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
			deadline = d
		}
		if err := t.conn.SetReadDeadline(deadline); err != nil {
			return fmt.Errorf("ipmi: %s: %w", step, netError(err))
		}
		// Re-check after arming the deadline: a cancellation that raced
		// with SetReadDeadline would otherwise be overwritten.
		if err := ctx.Err(); err != nil {
			return ctxError(step, err)
		}
		done, err := t.receive(ctx, step, match, &refused)
		if done || err != nil {
			return err
		}
	}
	if refused {
		return fmt.Errorf("%w: %s: no answer after %d attempt(s), port unreachable", ErrTimeout, step, attempts)
	}
	return fmt.Errorf("%w: %s: no answer after %d attempt(s)", ErrTimeout, step, attempts)
}

// send writes one datagram, retrying once when the socket reports a pending
// ICMP error from a previous datagram instead of sending.
func (t *transport) send(pkt []byte) error {
	_, err := t.conn.Write(pkt)
	if err != nil && isRefused(err) {
		_, err = t.conn.Write(pkt)
	}
	return err
}

// receive reads until match accepts a datagram (done) or the attempt's read
// deadline passes (not done, nil error).
func (t *transport) receive(ctx context.Context, step string, match func([]byte) bool, refused *bool) (bool, error) {
	for {
		n, err := t.conn.Read(t.buf)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return false, ctxError(step, ctxErr)
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				return false, nil
			}
			if isRefused(err) {
				*refused = true
				continue
			}
			return false, fmt.Errorf("ipmi: %s: receive: %w", step, netError(err))
		}
		if match(t.buf[:n]) {
			return true, nil
		}
	}
}

func isRefused(err error) bool { return errors.Is(err, syscall.ECONNREFUSED) }

// netError strips the *net.OpError wrapper (which repeats addresses) but
// keeps the cause; socket errors never carry credentials.
func netError(err error) error {
	var oe *net.OpError
	if errors.As(err, &oe) && oe.Err != nil {
		return oe.Err
	}
	return err
}

// ctxError reports a context error; a context deadline is also a timeout.
func ctxError(step string, err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%w: %s: %w", ErrTimeout, step, err)
	}
	return fmt.Errorf("ipmi: %s: %w", step, err)
}
