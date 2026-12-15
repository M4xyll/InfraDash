package integrations

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/infradash/infradash/internal/server/apitypes"
)

// flightGroup guarantees that at most one sync runs per integration: the
// scheduler skips a tick while a run is in flight, and a manual sync joins the
// run in flight instead of starting a second one.
type flightGroup struct {
	mu    sync.Mutex
	calls map[string]*flightCall
	wg    sync.WaitGroup
}

// flightCall is one run; done is closed once res is set.
type flightCall struct {
	done chan struct{}
	res  apitypes.OKMessage
	// waiters counts the callers that waited on the run (observability and
	// tests: proves that a manual sync joined a scheduled one).
	waiters atomic.Int32
}

func newFlightGroup() *flightGroup {
	return &flightGroup{calls: map[string]*flightCall{}}
}

// start launches fn for key in its own goroutine unless a run for key is
// already in flight, in which case that run is returned and started is false.
// fn runs detached from any request: a client hanging up must not abort a
// sync half-way.
func (g *flightGroup) start(key string, fn func() apitypes.OKMessage) (call *flightCall, started bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if c, ok := g.calls[key]; ok {
		return c, false
	}
	c := &flightCall{done: make(chan struct{})}
	g.calls[key] = c
	g.wg.Add(1)
	go func() {
		defer g.wg.Done()
		defer func() {
			g.mu.Lock()
			delete(g.calls, key)
			g.mu.Unlock()
			close(c.done)
		}()
		c.res = fn()
	}()
	return c, true
}

// running reports whether a run for key is in flight.
func (g *flightGroup) running(key string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	_, ok := g.calls[key]
	return ok
}

// wait returns the result of the call, or ctx's error if ctx ends first (the
// run itself goes on).
func (c *flightCall) wait(ctx context.Context) (apitypes.OKMessage, error) {
	c.waiters.Add(1)
	select {
	case <-c.done:
		return c.res, nil
	case <-ctx.Done():
		return apitypes.OKMessage{}, ctx.Err()
	}
}

// waitersOf returns the number of callers waiting on the run of key, or -1
// when no run is in flight.
func (g *flightGroup) waitersOf(key string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	c, ok := g.calls[key]
	if !ok {
		return -1
	}
	return int(c.waiters.Load())
}

// waitIdle blocks until no run is in flight (tests, shutdown).
func (g *flightGroup) waitIdle() { g.wg.Wait() }
