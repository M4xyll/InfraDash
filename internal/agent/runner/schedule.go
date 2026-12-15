package runner

import "time"

// changeCheckInterval is how often the inventory is re-collected to detect
// changes (agent-protocol.md §3).
const changeCheckInterval = 60 * time.Second

// reason explains why an inventory collection started.
type reason string

const (
	reasonStartup     reason = "startup"
	reasonInterval    reason = "interval"
	reasonCheck       reason = "change check"
	reasonRequested   reason = "requested by the server"
	reasonRefresh     reason = "refresh of an unsent inventory"
	reasonToggles     reason = "collector settings changed"
	reasonReauthorize reason = "agent re-authorized"
)

// schedule decides when to collect an inventory and whether a collected one
// must be sent. It is pure logic (no I/O, explicit time) owned by the runner
// loop.
type schedule struct {
	interval time.Duration // inventory_interval_seconds
	check    time.Duration // change-detection period

	forced       reason    // pending forced collection ("" = none)
	lastCollect  time.Time // start of the last collection
	lastAttempt  time.Time // last inventory delivered (or refused as too large)
	lastSentHash string
	tooLarge     string // hash of an inventory the server refused (413)
}

func newSchedule(interval time.Duration) *schedule {
	return &schedule{interval: interval, check: changeCheckInterval, forced: reasonStartup}
}

// force requests a collection at the next opportunity.
func (s *schedule) force(r reason) {
	if s.forced == "" {
		s.forced = r
	}
}

// due reports whether a collection should start now. pendingAt is the
// collection time of an inventory still waiting to be sent (zero if none):
// while one waits, it is only refreshed once it is older than the check
// period, so the eventual send is current without collecting on every retry.
func (s *schedule) due(now, pendingAt time.Time) (reason, bool) {
	sinceCollect := now.Sub(s.lastCollect)
	if !pendingAt.IsZero() {
		if now.Sub(pendingAt) >= s.check && sinceCollect >= s.check {
			return reasonRefresh, true
		}
		return "", false
	}
	if s.forced != "" {
		return s.forced, true
	}
	if sinceCollect < s.check {
		return "", false
	}
	if s.lastAttempt.IsZero() || now.Sub(s.lastAttempt) >= s.interval {
		return reasonInterval, true
	}
	return reasonCheck, true
}

// started records the start of a collection.
func (s *schedule) started(now time.Time) {
	s.lastCollect = now
	s.forced = ""
}

// offer reports whether a collected inventory must be sent: always, except
// for a change check that found the same hash as the last delivered one (or
// as the one the server refused as too large).
func (s *schedule) offer(r reason, hash string) bool {
	if r != reasonCheck {
		return true
	}
	return hash != s.lastSentHash && hash != s.tooLarge
}

// sent records a delivered inventory. Any forced request is satisfied by it.
func (s *schedule) sent(hash string, now time.Time) {
	s.lastAttempt, s.lastSentHash, s.tooLarge, s.forced = now, hash, "", ""
}

// refusedTooLarge records an inventory the server will never accept; it is
// retried only at the next interval.
func (s *schedule) refusedTooLarge(hash string, now time.Time) {
	s.lastAttempt, s.tooLarge = now, hash
}
