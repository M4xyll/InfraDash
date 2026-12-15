package auth

import (
	"sync"
	"time"
)

// Account lockout schedule: every lockThreshold consecutive failures lock the
// account, for baseLockDuration the first time and twice as long for every
// subsequent lock, capped at maxLockDuration. A successful login resets the
// counter (users.failed_login_count counts consecutive failures).
const (
	lockThreshold    = 5
	baseLockDuration = 15 * time.Minute
	maxLockDuration  = 24 * time.Hour
)

// maxMFAAttempts is the number of wrong 2FA codes accepted per pending
// session before the session is destroyed and the password must be re-entered.
const maxMFAAttempts = 5

// lockDuration returns how long the account must be locked after the given
// number of consecutive failures (0 when this failure does not trigger a lock).
func lockDuration(failures int) time.Duration {
	if failures < lockThreshold || failures%lockThreshold != 0 {
		return 0
	}
	d := baseLockDuration
	for n := failures / lockThreshold; n > 1; n-- {
		d *= 2
		if d >= maxLockDuration {
			return maxLockDuration
		}
	}
	return d
}

// isLocked reports whether lockedUntil is in the future.
func isLocked(lockedUntil *time.Time, now time.Time) bool {
	return lockedUntil != nil && now.Before(*lockedUntil)
}

// attemptCounter counts failures per key (e.g. pending session id) in memory,
// forgetting keys after ttl without activity.
type attemptCounter struct {
	ttl time.Duration
	mu  sync.Mutex
	m   map[string]attemptEntry
}

type attemptEntry struct {
	n       int
	expires time.Time
}

func newAttemptCounter(ttl time.Duration) *attemptCounter {
	return &attemptCounter{ttl: ttl, m: map[string]attemptEntry{}}
}

// Fail records a failure and returns the number of failures so far.
func (c *attemptCounter) Fail(key string, now time.Time) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.m[key]
	if !now.Before(e.expires) {
		e = attemptEntry{}
	}
	e.n++
	e.expires = now.Add(c.ttl)
	c.m[key] = e
	return e.n
}

// Reset forgets key.
func (c *attemptCounter) Reset(key string) {
	c.mu.Lock()
	delete(c.m, key)
	c.mu.Unlock()
}

// Sweep removes expired keys.
func (c *attemptCounter) Sweep(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, e := range c.m {
		if !now.Before(e.expires) {
			delete(c.m, k)
		}
	}
}
