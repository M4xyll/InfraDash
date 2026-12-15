package collector

import (
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// problemLogEvery is the minimum delay between two logs of the same
// persisting failure.
const problemLogEvery = 5 * time.Minute

// problemLog logs collector failures without flooding the journal: the first
// failure of a key is logged, then at most once per problemLogEvery with the
// number of suppressed occurrences; recovery is logged once.
type problemLog struct {
	log   *slog.Logger
	now   func() time.Time
	every time.Duration

	mu    sync.Mutex
	state map[string]*problemState
}

type problemState struct {
	failing    bool
	lastLogged time.Time
	suppressed int
}

func newProblemLog(log *slog.Logger, now func() time.Time) *problemLog {
	return &problemLog{log: log, now: now, every: problemLogEvery, state: map[string]*problemState{}}
}

// failure records a failure of key; it reports whether it was logged.
func (p *problemLog) failure(key string, err error) bool {
	p.mu.Lock()
	st := p.state[key]
	if st == nil {
		st = &problemState{}
		p.state[key] = st
	}
	now := p.now()
	logIt := !st.failing || now.Sub(st.lastLogged) >= p.every
	suppressed := st.suppressed
	st.failing = true
	if logIt {
		st.lastLogged, st.suppressed = now, 0
	} else {
		st.suppressed++
	}
	p.mu.Unlock()

	if logIt {
		attrs := []any{"collector", key, "err", err.Error()}
		if suppressed > 0 {
			attrs = append(attrs, "repeated", suppressed)
		}
		p.log.Warn("collector failed", attrs...)
	}
	return logIt
}

// success records that key works again; a recovery after a failure is logged.
func (p *problemLog) success(key string) {
	p.mu.Lock()
	st := p.state[key]
	recovered := st != nil && st.failing
	if recovered {
		st.failing, st.suppressed = false, 0
	}
	p.mu.Unlock()
	if recovered {
		p.log.Info("collector recovered", "collector", key)
	}
}

// guard runs fn, converting a panic into an error so one faulty collector
// never takes the agent down.
func guard(fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return fn()
}
