package realtime

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/coder/websocket"

	"github.com/infradash/infradash/internal/server/events"
)

const (
	// maxConnections bounds WebSockets for the whole server.
	maxConnections = 1000
	// maxConnectionsPerUser bounds WebSockets per user (tabs, TV screens...).
	maxConnectionsPerUser = 20
	// busBuffer is the event bus subscription buffer of the hub.
	busBuffer = 1024
)

var (
	errHubClosed          = errors.New("realtime: shutting down")
	errTooManyConnections = errors.New("realtime: connection limit reached")
	errTooManyForUser     = errors.New("realtime: per-user connection limit reached")
)

// hub tracks connected clients and fans bus events out to them.
type hub struct {
	log        *slog.Logger
	maxTotal   int
	maxPerUser int

	mu          sync.RWMutex
	clients     map[*client]struct{}
	perUser     map[string]int
	closing     bool
	drained     chan struct{}
	drainedOnce sync.Once
}

func newHub(log *slog.Logger, maxTotal, maxPerUser int) *hub {
	return &hub{
		log:        log,
		maxTotal:   maxTotal,
		maxPerUser: maxPerUser,
		clients:    map[*client]struct{}{},
		perUser:    map[string]int{},
		drained:    make(chan struct{}),
	}
}

// register admits a client, enforcing the connection limits.
func (h *hub) register(c *client) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch {
	case h.closing:
		return errHubClosed
	case len(h.clients) >= h.maxTotal:
		return errTooManyConnections
	case h.perUser[c.userID] >= h.maxPerUser:
		return errTooManyForUser
	}
	h.clients[c] = struct{}{}
	h.perUser[c.userID]++
	return nil
}

func (h *hub) unregister(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.clients[c]; !ok {
		return
	}
	delete(h.clients, c)
	if h.perUser[c.userID]--; h.perUser[c.userID] <= 0 {
		delete(h.perUser, c.userID)
	}
	if h.closing && len(h.clients) == 0 {
		h.markDrained()
	}
}

// count returns the number of registered clients.
func (h *hub) count() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

// broadcast delivers a bus event to every subscribed and permitted client.
// It never blocks: slow clients are terminated by enqueue.
func (h *hub) broadcast(e events.Event) {
	topic := events.TopicOf(e.Type)
	if topic == "" {
		return
	}
	msg, err := encodeEvent(topic, e)
	if err != nil {
		h.log.Error("realtime: cannot encode event", "event", e.Type, "err", err)
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients {
		// Clients being disconnected are skipped; an overflowing client is
		// terminated by enqueue and its session logs the reason.
		if c.wants(topic) && !c.stopped() {
			c.enqueue(msg)
		}
	}
}

// run forwards bus events until ctx is cancelled, then shuts the hub down.
func (h *hub) run(ctx context.Context, sub *events.Subscription) {
	defer sub.Close()
	for {
		select {
		case <-ctx.Done():
			h.shutdown()
			return
		case e, ok := <-sub.C:
			if !ok {
				h.shutdown()
				return
			}
			h.broadcast(e)
		}
	}
}

// shutdown refuses new clients and asks every session to close with 1001.
// It is idempotent.
func (h *hub) shutdown() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closing {
		return
	}
	h.closing = true
	for c := range h.clients {
		c.terminate(websocket.StatusGoingAway, "server shutting down")
	}
	if len(h.clients) == 0 {
		h.markDrained()
	}
}

func (h *hub) markDrained() {
	h.drainedOnce.Do(func() { close(h.drained) })
}

// wait blocks until every session ended after shutdown, or ctx is done.
func (h *hub) wait(ctx context.Context) error {
	select {
	case <-h.drained:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
