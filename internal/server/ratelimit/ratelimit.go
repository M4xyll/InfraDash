// Package ratelimit provides a keyed token-bucket limiter (per IP, per account,
// per agent...) with automatic eviction of idle keys.
package ratelimit

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/infradash/infradash/internal/server/httpx"
)

// Limiter is a set of token buckets keyed by string.
type Limiter struct {
	limit rate.Limit
	burst int

	mu      sync.Mutex
	buckets map[string]*bucket
}

type bucket struct {
	lim  *rate.Limiter
	seen time.Time
}

// New creates a limiter allowing `burst` immediate events then `limit` per second.
func New(limit rate.Limit, burst int) *Limiter {
	return &Limiter{limit: limit, burst: burst, buckets: map[string]*bucket{}}
}

// PerMinute builds a limiter of n events per minute with burst n.
func PerMinute(n int) *Limiter { return New(rate.Limit(float64(n)/60.0), n) }

func (l *Limiter) get(key string) *rate.Limiter {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{lim: rate.NewLimiter(l.limit, l.burst)}
		l.buckets[key] = b
	}
	b.seen = time.Now()
	return b.lim
}

// Allow consumes one token for key.
func (l *Limiter) Allow(key string) bool { return l.get(key).Allow() }

// AllowOrRetry consumes one token; when denied it returns the wait duration.
func (l *Limiter) AllowOrRetry(key string) (bool, time.Duration) {
	lim := l.get(key)
	r := lim.Reserve()
	if !r.OK() {
		return false, time.Minute
	}
	d := r.Delay()
	if d == 0 {
		return true, 0
	}
	r.Cancel()
	return false, d
}

// Run evicts keys idle for longer than idle, until ctx is done.
func (l *Limiter) Run(ctx context.Context, idle time.Duration) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			l.mu.Lock()
			for k, b := range l.buckets {
				if now.Sub(b.seen) > idle {
					delete(l.buckets, k)
				}
			}
			l.mu.Unlock()
		}
	}
}

// Middleware rate-limits requests by keyFn(r) (e.g. client IP) and answers 429
// with Retry-After when exceeded.
func (l *Limiter) Middleware(keyFn func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ok, wait := l.AllowOrRetry(keyFn(r))
			if !ok {
				w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
				httpx.WriteError(w, r, httpx.RateLimited())
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ByClientIP is a key function using the resolved client IP.
func ByClientIP(r *http.Request) string {
	if ip := httpx.ClientIPString(r.Context()); ip != "" {
		return ip
	}
	return "unknown"
}
