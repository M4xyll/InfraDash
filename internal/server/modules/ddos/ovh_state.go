package ddos

import (
	"sync"
	"time"
)

const (
	// ovhClockTTL is how long a measured API clock offset is reused.
	ovhClockTTL = 30 * time.Minute
	// ovhStatsBackoff pauses traffic statistics calls after the API refused
	// them (the endpoint is not available on every account / API version).
	ovhStatsBackoff = 6 * time.Hour
)

// ovhState keeps what must survive between syncs of OVH integrations (runners
// are rebuilt for every sync), keyed by integration id.
type ovhState struct {
	mu      sync.Mutex
	clocks  map[string]ovhClock
	noStats map[string]time.Time // integration id -> retry after
}

type ovhClock struct {
	delta    time.Duration
	measured time.Time
}

func newOVHState() *ovhState {
	return &ovhState{clocks: map[string]ovhClock{}, noStats: map[string]time.Time{}}
}

// clock returns a cached offset for key when still fresh.
func (s *ovhState) clock(key string, now time.Time) (time.Duration, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.clocks[key]
	if !ok || now.Sub(c.measured) > ovhClockTTL {
		return 0, false
	}
	return c.delta, true
}

func (s *ovhState) setClock(key string, delta time.Duration, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clocks[key] = ovhClock{delta: delta, measured: now}
}

// statsAllowed reports whether statistics calls may be attempted.
func (s *ovhState) statsAllowed(id string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	until, ok := s.noStats[id]
	if ok && now.After(until) {
		delete(s.noStats, id)
		return true
	}
	return !ok
}

func (s *ovhState) disableStats(id string, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.noStats[id] = now.Add(ovhStatsBackoff)
}
