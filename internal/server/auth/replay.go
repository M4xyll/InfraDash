package auth

import (
	"sync"
	"time"
)

// replayTTL is how long the last accepted step is remembered. A TOTP code is
// valid for at most (2·skew+1) periods (90 s), so after two minutes a replayed
// code is rejected by matchTOTP anyway and the entry can be forgotten.
const replayTTL = 2 * time.Minute

// replayGuard implements the RFC 6238 §5.2 rule "a code must not be accepted
// twice": per user it remembers the last accepted time step and only accepts
// strictly newer steps.
//
// The state is kept in memory only. After a restart the window during which
// a just-used code could be replayed is at most replayTTL, and replaying still
// requires the attacker to also hold the password (login) or the session (2FA
// management), so persistence is not worth a database write per login.
type replayGuard struct {
	mu   sync.Mutex
	last map[string]replayEntry
}

type replayEntry struct {
	step    int64
	expires time.Time
}

func newReplayGuard() *replayGuard {
	return &replayGuard{last: map[string]replayEntry{}}
}

// Accept atomically checks and records step for userID. It returns false when
// step is not newer than the last accepted step (a replay).
func (g *replayGuard) Accept(userID string, step int64, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if e, ok := g.last[userID]; ok && now.Before(e.expires) && step <= e.step {
		return false
	}
	g.last[userID] = replayEntry{step: step, expires: now.Add(replayTTL)}
	return true
}

// Forget drops the state of a user (2FA disabled or reset).
func (g *replayGuard) Forget(userID string) {
	g.mu.Lock()
	delete(g.last, userID)
	g.mu.Unlock()
}

// Sweep removes expired entries.
func (g *replayGuard) Sweep(now time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for k, e := range g.last {
		if !now.Before(e.expires) {
			delete(g.last, k)
		}
	}
}
