package notifications

import (
	"context"
	"sync"
	"time"
)

// cacheTTL bounds staleness should a change bypass invalidate (e.g. SQL run
// by hand); CRUD through the API invalidates immediately.
const cacheTTL = time.Minute

// channelLoader loads the enabled channels, secrets decrypted.
type channelLoader func(ctx context.Context) ([]*runtimeChannel, error)

// channelCache keeps the enabled channels in memory so the dispatcher does
// not query and decrypt on every event.
type channelCache struct {
	load channelLoader
	now  func() time.Time

	mu       sync.Mutex
	gen      uint64 // bumped by invalidate; a load started before is discarded
	valid    bool
	loadedAt time.Time
	items    []*runtimeChannel
}

func newChannelCache(load channelLoader, now func() time.Time) *channelCache {
	return &channelCache{load: load, now: now}
}

// enabled returns the enabled channels (shared, read-only).
func (c *channelCache) enabled(ctx context.Context) ([]*runtimeChannel, error) {
	c.mu.Lock()
	if c.valid && c.now().Sub(c.loadedAt) < cacheTTL {
		items := c.items
		c.mu.Unlock()
		return items, nil
	}
	gen := c.gen
	c.mu.Unlock()

	items, err := c.load(ctx)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	if c.gen == gen {
		c.items, c.valid, c.loadedAt = items, true, c.now()
	}
	c.mu.Unlock()
	return items, nil
}

// invalidate forces the next enabled call to reload.
func (c *channelCache) invalidate() {
	c.mu.Lock()
	c.gen++
	c.valid = false
	c.items = nil
	c.mu.Unlock()
}

// byID indexes channels by id.
func byID(chans []*runtimeChannel) map[string]*runtimeChannel {
	out := make(map[string]*runtimeChannel, len(chans))
	for _, ch := range chans {
		out[ch.ID] = ch
	}
	return out
}
