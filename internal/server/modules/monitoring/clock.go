package monitoring

import "time"

// clock abstracts time for the scheduler so tests can drive it.
type clock interface {
	Now() time.Time
	// NewTimer returns a channel receiving once after d and a stop function.
	NewTimer(d time.Duration) (<-chan time.Time, func())
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

func (realClock) NewTimer(d time.Duration) (<-chan time.Time, func()) {
	t := time.NewTimer(d)
	return t.C, func() { t.Stop() }
}
