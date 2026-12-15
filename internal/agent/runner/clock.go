package runner

import "time"

// Clock abstracts time so the loop can be tested deterministically.
type Clock interface {
	Now() time.Time
	// After fires once after d (immediately when d <= 0). Unused channels are
	// garbage collected (Go ≥ 1.23), so abandoned waits do not leak.
	After(d time.Duration) <-chan time.Time
}

// realClock is the wall clock.
type realClock struct{}

// Now returns the wall clock time.
func (realClock) Now() time.Time { return time.Now() }

// After waits on the real clock.
func (realClock) After(d time.Duration) <-chan time.Time { return time.After(d) }
