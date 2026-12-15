package realtime

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"net"
	"sync"
	"time"

	"github.com/coder/websocket"
	"golang.org/x/time/rate"
)

const (
	// readLimit bounds a client message (they are tiny JSON objects).
	readLimit = 4 << 10
	// pingInterval is the WebSocket-level keepalive period.
	pingInterval = 30 * time.Second
	// writeTimeout bounds every write (and the wait for a pong).
	writeTimeout = 10 * time.Second
	// clientMessageRate / clientMessageBurst throttle client messages; a
	// client exceeding them is disconnected (policy violation).
	clientMessageRate  = 5
	clientMessageBurst = 20
	// maxConnectionAge (+ up to maxConnectionJitter) forces periodic
	// reconnection so that revoked sessions and permission changes apply to
	// long-lived dashboards; the jitter spreads reconnections after restarts.
	maxConnectionAge    = 55 * time.Minute
	maxConnectionJitter = 10 * time.Minute
)

// session drives one accepted WebSocket: a reader goroutine (client messages),
// a pinger goroutine (keepalive) and the writer loop (runs in the caller).
type session struct {
	conn   *websocket.Conn
	client *client
	log    *slog.Logger
	maxAge time.Duration
}

func connectionMaxAge() time.Duration {
	return maxConnectionAge + rand.N(maxConnectionJitter)
}

// run serves the connection until it ends and returns once every goroutine
// of the session has exited.
func (s *session) run() {
	// The http.Request context must not be used after a hijack; the session
	// owns its lifetime instead and is stopped through client.terminate.
	ctx, cancel := context.WithCancel(context.Background())
	readDone := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		defer close(readDone)
		s.readLoop(ctx)
	})
	wg.Go(func() { s.pingLoop(ctx) })

	code, reason := s.writeLoop(readDone)
	if code == 0 {
		_ = s.conn.CloseNow()
	} else {
		// Sends the close frame and waits (bounded by the library) for the
		// peer's acknowledgement, read by the still-running reader.
		_ = s.conn.Close(code, reason)
	}
	cancel()
	wg.Wait()

	level := slog.LevelDebug
	if code == websocket.StatusPolicyViolation {
		level = slog.LevelWarn
	}
	s.log.Log(context.Background(), level, "realtime: connection closed",
		"user_id", s.client.userID, "code", int(code), "reason", reason)
}

// writeLoop writes queued messages until the session must end and returns the
// close code to send (0 = close without handshake: peer gone or broken).
func (s *session) writeLoop(readDone <-chan struct{}) (websocket.StatusCode, string) {
	lifetime := time.NewTimer(s.maxAge)
	defer lifetime.Stop()
	for {
		select {
		case <-s.client.stop:
			return s.client.stopCode, s.client.stopReason
		case <-readDone:
			return 0, "connection closed by peer"
		case <-lifetime.C:
			return websocket.StatusGoingAway, "connection lifetime exceeded, reconnect"
		case msg := <-s.client.send:
			ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
			err := s.conn.Write(ctx, websocket.MessageText, msg)
			cancel()
			if err != nil {
				return 0, "write failed"
			}
		}
	}
}

// readLoop handles client messages until the connection fails or closes.
func (s *session) readLoop(ctx context.Context) {
	limiter := rate.NewLimiter(clientMessageRate, clientMessageBurst)
	for {
		typ, data, err := s.conn.Read(ctx)
		if err != nil {
			if websocket.CloseStatus(err) == -1 && !errors.Is(err, context.Canceled) && !errors.Is(err, net.ErrClosed) {
				s.log.Debug("realtime: read failed", "user_id", s.client.userID, "err", err)
			}
			return
		}
		if !limiter.Allow() {
			s.client.terminate(websocket.StatusPolicyViolation, "too many messages")
			return
		}
		if typ != websocket.MessageText {
			continue
		}
		msg, ok := parseClientMessage(data)
		if !ok {
			continue
		}
		switch msg.Type {
		case msgSubscribe:
			s.client.subscribe(msg.Topics)
		case msgUnsubscribe:
			s.client.unsubscribe(msg.Topics)
		case msgPing:
			s.client.enqueue(pongMessage)
		}
	}
}

// pingLoop sends WebSocket pings and terminates unresponsive peers.
func (s *session) pingLoop(ctx context.Context) {
	t := time.NewTicker(pingInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			pctx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := s.conn.Ping(pctx)
			cancel()
			if err != nil {
				if ctx.Err() == nil {
					s.client.terminate(0, "ping timeout")
				}
				return
			}
		}
	}
}
