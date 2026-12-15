package telemetry

import (
	"sync"
	"time"
)

// logThrottle lets a message through at most once per period per key.
type logThrottle struct {
	mu     sync.Mutex
	period time.Duration
	last   map[string]time.Time
}

func newLogThrottle(period time.Duration) *logThrottle {
	return &logThrottle{period: period, last: map[string]time.Time{}}
}

func (t *logThrottle) allow(key string, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if last, ok := t.last[key]; ok && now.Sub(last) < t.period {
		return false
	}
	t.last[key] = now
	return true
}

// prune forgets keys older than the period (they would be allowed anyway).
func (t *logThrottle) prune(now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, last := range t.last {
		if now.Sub(last) >= t.period {
			delete(t.last, k)
		}
	}
}
