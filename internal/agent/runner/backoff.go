package runner

import "time"

// Backoff bounds (agent-protocol.md §3: 1 s → 60 s with jitter).
const (
	backoffMin = time.Second
	backoffMax = 60 * time.Second
)

// backoff computes exponential retry delays with ±20 % jitter, clamped to
// [min, max]. Jitter spreads the reconnections of many agents after a server
// restart. Not safe for concurrent use (owned by the runner loop).
type backoff struct {
	min, max time.Duration
	attempt  int
	rand     func() float64 // [0, 1)
}

func newBackoff(rand func() float64) *backoff {
	return &backoff{min: backoffMin, max: backoffMax, rand: rand}
}

// Next returns the delay before the next attempt and advances the sequence.
func (b *backoff) Next() time.Duration {
	base := b.min
	for i := 0; i < b.attempt && base < b.max; i++ {
		base *= 2
	}
	if base > b.max {
		base = b.max
	}
	if b.attempt < 32 {
		b.attempt++
	}
	d := time.Duration(float64(base) * (0.8 + 0.4*b.rand()))
	return min(max(d, b.min), b.max)
}

// Reset restarts the sequence after a success.
func (b *backoff) Reset() { b.attempt = 0 }

// Failures returns the number of consecutive failures recorded.
func (b *backoff) Failures() int { return b.attempt }
