package telemetry

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Report rate limiting. The shared ratelimit.Limiter applies one rate to
// every key, but agents report at their own configured interval (5 s to 1 h),
// so each agent gets a bucket sized from its interval: reportRateFactor times
// the configured rate, with a burst absorbing restarts and the immediate
// resend that follows a 413.
const (
	reportRateFactor = 4
	reportBurst      = 8
)

type agentLimiter struct {
	mu      sync.Mutex
	buckets map[string]*agentBucket
}

type agentBucket struct {
	lim      *rate.Limiter
	interval int
	seen     time.Time
}

func newAgentLimiter() *agentLimiter {
	return &agentLimiter{buckets: map[string]*agentBucket{}}
}

// reportLimit is the allowed report rate for an interval in seconds.
func reportLimit(interval int) rate.Limit {
	interval = max(interval, minReportInterval)
	return rate.Limit(float64(reportRateFactor) / float64(interval))
}

// allow consumes one report for agentID; when denied it returns how long the
// agent should wait.
func (l *agentLimiter) allow(agentID string, interval int, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	b, ok := l.buckets[agentID]
	if !ok {
		b = &agentBucket{lim: rate.NewLimiter(reportLimit(interval), reportBurst), interval: interval}
		l.buckets[agentID] = b
	} else if b.interval != interval {
		b.lim.SetLimitAt(now, reportLimit(interval))
		b.interval = interval
	}
	b.seen = now
	l.mu.Unlock()

	res := b.lim.ReserveN(now, 1)
	if !res.OK() {
		return false, time.Minute
	}
	if d := res.DelayFrom(now); d > 0 {
		res.CancelAt(now)
		return false, d
	}
	return true, 0
}

// prune forgets agents idle for longer than idle.
func (l *agentLimiter) prune(now time.Time, idle time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for id, b := range l.buckets {
		if now.Sub(b.seen) > idle {
			delete(l.buckets, id)
		}
	}
}
