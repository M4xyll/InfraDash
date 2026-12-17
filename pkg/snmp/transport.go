package snmp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"time"
)

// maxDatagram is the receive buffer: the largest datagram we read. Anything
// longer is truncated by the kernel and then fails to decode.
const maxDatagram = 64 << 10

var (
	errUnexpectedMessage = errors.New("snmp: unexpected message type or version")
	errStaleResponse     = errors.New("snmp: response to another request")
)

// verdict tells roundTrip what to do with a datagram.
type verdict int

const (
	// keepWaiting: the datagram is not the answer; with a non-nil error it
	// was unusable and the reason is kept for the final timeout message.
	keepWaiting verdict = iota
	// finished: the exchange is over, with the handler's error (nil = success).
	finished
)

// transport is one Get's connected socket and settings.
type transport struct {
	ctx  context.Context
	conn net.Conn
	cfg  Config
	buf  []byte
}

// roundTrip sends build()'s message and feeds every datagram received to
// handle until it reports finished. On a per-attempt timeout it calls build
// again and resends, up to cfg.attempts() sends in total. The connected
// socket already drops datagrams from other sources; handle drops the rest.
func (t *transport) roundTrip(build func() ([]byte, error), handle func([]byte) (verdict, error)) error {
	var (
		ignored    int
		lastReason error
	)
	for attempt := 0; attempt < t.cfg.attempts(); attempt++ {
		if err := t.ctx.Err(); err != nil {
			return ctxError(err)
		}
		msg, err := build()
		if err != nil {
			return err
		}
		if len(msg) > advertisedMaxSize {
			return fmt.Errorf("snmp: request of %d octets does not fit in a datagram", len(msg))
		}
		deadline := time.Now().Add(t.cfg.timeout())
		if d, ok := t.ctx.Deadline(); ok && d.Before(deadline) {
			deadline = d
		}
		if err := t.conn.SetDeadline(deadline); err != nil {
			return fmt.Errorf("snmp: set deadline: %w", err)
		}
		// Get's context.AfterFunc wakes a blocked Read by moving the deadline
		// to now; a cancellation that landed just before SetDeadline above
		// would have been overwritten, hence this second check.
		if err := t.ctx.Err(); err != nil {
			return ctxError(err)
		}
		if _, err := t.conn.Write(msg); err != nil {
			if cerr := t.ctx.Err(); cerr != nil {
				return ctxError(cerr)
			}
			return fmt.Errorf("snmp: send: %w", err)
		}
		for {
			n, err := t.conn.Read(t.buf)
			if err != nil {
				if cerr := t.ctx.Err(); cerr != nil {
					return ctxError(cerr)
				}
				if !isTimeout(err) {
					return fmt.Errorf("snmp: receive: %w", err)
				}
				// The read deadline may be the context's own deadline firing a
				// hair before ctx.Err() reports it.
				if d, ok := t.ctx.Deadline(); ok && !time.Now().Before(d) {
					return ctxError(context.DeadlineExceeded)
				}
				break
			}
			v, err := handle(t.buf[:n])
			if v == finished {
				return err
			}
			if err != nil {
				ignored++
				lastReason = err
			}
		}
	}
	if lastReason != nil {
		return fmt.Errorf("%w (ignored %d unusable datagram(s), last: %v)", ErrTimeout, ignored, lastReason)
	}
	return ErrTimeout
}

func isTimeout(err error) bool {
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// ctxError maps a context error. A deadline counts as a timeout so callers
// can test errors.Is(err, ErrTimeout) regardless of where the limit came from.
func ctxError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%w: %w", ErrTimeout, err)
	}
	return fmt.Errorf("snmp: %w", err)
}
