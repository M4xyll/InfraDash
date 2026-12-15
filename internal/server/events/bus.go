// Package events is the in-process publish/subscribe bus decoupling modules:
// producers (status engine, telemetry, integrations...) publish, consumers
// (realtime hub, notifications...) subscribe. Publishing never blocks: events
// are dropped for subscribers whose buffer is full (and a warning is logged).
package events

import (
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

// Event is a typed message on the bus. Data must be JSON-serialisable; it is
// sent as-is to WebSocket clients.
type Event struct {
	Type string    `json:"type"`
	Data any       `json:"data"`
	At   time.Time `json:"at"`
}

// Bus is a fan-out event bus.
type Bus struct {
	log    *slog.Logger
	mu     sync.RWMutex
	subs   map[uint64]*Subscription
	nextID atomic.Uint64
}

// NewBus creates a bus.
func NewBus(log *slog.Logger) *Bus {
	return &Bus{log: log, subs: map[uint64]*Subscription{}}
}

// Subscription receives events on C until Close is called.
type Subscription struct {
	C       <-chan Event
	ch      chan Event
	id      uint64
	name    string
	types   map[string]bool // empty = all
	bus     *Bus
	once    sync.Once
	dropped atomic.Uint64
}

// Subscribe registers a subscriber. name is used in logs; buffer is the channel
// capacity (min 16); types filters event types (none = all).
func (b *Bus) Subscribe(name string, buffer int, types ...string) *Subscription {
	if buffer < 16 {
		buffer = 16
	}
	ch := make(chan Event, buffer)
	s := &Subscription{C: ch, ch: ch, name: name, bus: b, types: map[string]bool{}}
	for _, t := range types {
		s.types[t] = true
	}
	s.id = b.nextID.Add(1)
	b.mu.Lock()
	b.subs[s.id] = s
	b.mu.Unlock()
	return s
}

// Close unregisters the subscription and closes its channel.
func (s *Subscription) Close() {
	s.once.Do(func() {
		s.bus.mu.Lock()
		delete(s.bus.subs, s.id)
		s.bus.mu.Unlock()
		close(s.ch)
	})
}

// Publish sends an event to all matching subscribers without blocking.
func (b *Bus) Publish(eventType string, data any) {
	e := Event{Type: eventType, Data: data, At: time.Now().UTC()}
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, s := range b.subs {
		if len(s.types) > 0 && !s.types[eventType] {
			continue
		}
		select {
		case s.ch <- e:
		default:
			if n := s.dropped.Add(1); n == 1 || n%1000 == 0 {
				b.log.Warn("event bus: subscriber too slow, dropping events",
					"subscriber", s.name, "event", eventType, "dropped_total", n)
			}
		}
	}
}
