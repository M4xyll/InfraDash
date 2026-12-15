package realtime

import (
	"sync"

	"github.com/coder/websocket"

	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/internal/server/identity"
)

// sendQueueSize is the per-client outbound buffer; a client that falls this
// far behind is disconnected instead of slowing everyone down.
const sendQueueSize = 256

// client is one WebSocket subscriber. Its permissions are frozen at ticket
// issue time.
type client struct {
	userID  string
	allowed map[string]bool // topics the principal snapshot may receive
	send    chan []byte

	mu     sync.RWMutex
	topics map[string]bool // subscribed topics, always ⊆ allowed

	stopOnce   sync.Once
	stop       chan struct{}
	stopCode   websocket.StatusCode // 0 = close without handshake
	stopReason string
}

func newClient(p *identity.Principal, queue int) *client {
	return &client{
		userID:  p.UserID,
		allowed: allowedTopics(p),
		send:    make(chan []byte, queue),
		topics:  map[string]bool{},
		stop:    make(chan struct{}),
	}
}

// allowedTopics returns the topics p may receive (any permission of
// events.TopicPermissions[topic]).
func allowedTopics(p *identity.Principal) map[string]bool {
	out := make(map[string]bool, len(events.TopicPermissions))
	for topic, perms := range events.TopicPermissions {
		if p.HasAny(perms...) {
			out[topic] = true
		}
	}
	return out
}

// subscribe adds the permitted topics among topics; unknown or forbidden
// topics are silently ignored.
func (c *client) subscribe(topics []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, t := range topics {
		if c.allowed[t] {
			c.topics[t] = true
		}
	}
}

func (c *client) unsubscribe(topics []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, t := range topics {
		delete(c.topics, t)
	}
}

// wants reports whether an event of topic must be delivered to the client.
// The permission is re-checked even though topics ⊆ allowed (defence in depth).
func (c *client) wants(topic string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.topics[topic] && c.allowed[topic]
}

// enqueue queues msg without blocking. On overflow the client is terminated
// with a policy violation and false is returned.
func (c *client) enqueue(msg []byte) bool {
	select {
	case c.send <- msg:
		return true
	default:
		c.terminate(websocket.StatusPolicyViolation, "send queue overflow")
		return false
	}
}

// stopped reports whether the client was asked to disconnect.
func (c *client) stopped() bool {
	select {
	case <-c.stop:
		return true
	default:
		return false
	}
}

// terminate asks the session to close the connection with code/reason. Only
// the first call wins.
func (c *client) terminate(code websocket.StatusCode, reason string) {
	c.stopOnce.Do(func() {
		c.stopCode, c.stopReason = code, reason
		close(c.stop)
	})
}
