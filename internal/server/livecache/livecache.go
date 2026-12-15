// Package livecache keeps the latest live metrics of every asset in memory.
// The telemetry module writes it on each agent report; inventory, views and
// monitoring read it to decorate responses without hitting metric tables.
package livecache

import (
	"sync"
	"time"

	"github.com/infradash/infradash/internal/server/events"
)

// TTL after which a sample is considered stale and no longer returned.
const TTL = 5 * time.Minute

// Cache is a concurrency-safe map asset_id → latest sample.
type Cache struct {
	mu sync.RWMutex
	m  map[string]events.LiveMetrics
}

// New creates an empty cache.
func New() *Cache { return &Cache{m: map[string]events.LiveMetrics{}} }

// Set stores the latest sample of an asset.
func (c *Cache) Set(s events.LiveMetrics) {
	c.mu.Lock()
	c.m[s.AssetID] = s
	c.mu.Unlock()
}

// Get returns the latest non-stale sample of an asset.
func (c *Cache) Get(assetID string) (events.LiveMetrics, bool) {
	c.mu.RLock()
	s, ok := c.m[assetID]
	c.mu.RUnlock()
	if !ok || time.Since(s.TS) > TTL {
		return events.LiveMetrics{}, false
	}
	return s, true
}

// All returns every non-stale sample.
func (c *Cache) All() []events.LiveMetrics {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]events.LiveMetrics, 0, len(c.m))
	for _, s := range c.m {
		if time.Since(s.TS) <= TTL {
			out = append(out, s)
		}
	}
	return out
}

// Delete removes an asset (on asset deletion).
func (c *Cache) Delete(assetID string) {
	c.mu.Lock()
	delete(c.m, assetID)
	c.mu.Unlock()
}

// Prune removes stale entries; call periodically.
func (c *Cache) Prune() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, s := range c.m {
		if time.Since(s.TS) > TTL {
			delete(c.m, k)
		}
	}
}
