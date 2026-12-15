package monitoring

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeClock is a manually advanced clock.
type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	timers map[int]*fakeTimer
	nextID int
}

type fakeTimer struct {
	at time.Time
	ch chan time.Time
}

func newFakeClock(t0 time.Time) *fakeClock {
	return &fakeClock{now: t0, timers: map[int]*fakeTimer{}}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) NewTimer(d time.Duration) (<-chan time.Time, func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch := make(chan time.Time, 1)
	if d <= 0 {
		ch <- c.now
		return ch, func() {}
	}
	c.nextID++
	id := c.nextID
	c.timers[id] = &fakeTimer{at: c.now.Add(d), ch: ch}
	return ch, func() {
		c.mu.Lock()
		delete(c.timers, id)
		c.mu.Unlock()
	}
}

// Advance moves time forward and fires due timers.
func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	for id, t := range c.timers {
		if !t.at.After(c.now) {
			t.ch <- c.now
			delete(c.timers, id)
		}
	}
}

// waitTimer blocks until the loop is idle, waiting on a timer.
func (c *fakeClock) waitTimer(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		c.mu.Lock()
		n := len(c.timers)
		c.mu.Unlock()
		if n > 0 {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("scheduler never armed a timer")
}

var t0 = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

func TestSchedQueueOrdering(t *testing.T) {
	q := newSchedQueue()
	q.upsert("a", 10*time.Second, t0.Add(5*time.Second))
	q.upsert("b", 10*time.Second, t0.Add(1*time.Second))
	q.upsert("c", 30*time.Second, t0.Add(3*time.Second))

	if _, ok := q.nextDue(t0); ok {
		t.Fatal("nothing is due at t0")
	}
	now := t0.Add(5 * time.Second)
	var got []string
	for {
		id, ok := q.nextDue(now)
		if !ok {
			break
		}
		got = append(got, id)
	}
	if want := []string{"b", "c", "a"}; !equal(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}
	// still running: due again but skipped (rescheduled, not returned)
	if id, ok := q.nextDue(now.Add(10 * time.Second)); ok {
		t.Fatalf("running monitor %s returned again", id)
	}
	for _, id := range []string{"a", "b", "c"} {
		q.finished(id)
	}
	// a and b were pushed to now+10s+10s by the skip above, c to now+10s+30s
	if next, _ := q.peekNext(); !next.Equal(now.Add(20 * time.Second)) {
		t.Fatalf("next run %v", next)
	}
	q.remove("b")
	if q.has("b") || q.Len() != 2 {
		t.Fatal("remove failed")
	}
	id, ok := q.nextDue(now.Add(20 * time.Second))
	if !ok || id != "a" {
		t.Fatalf("expected a, got %q %v", id, ok)
	}
	// upsert of an existing entry reschedules it in place
	q.upsert("c", time.Minute, now)
	if id, ok := q.nextDue(now); !ok || id != "c" {
		t.Fatalf("rescheduled c not due: %q %v", id, ok)
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func newTestScheduler(clk clock, items []schedItem, check func(context.Context, string)) *scheduler {
	s := newScheduler(slog.New(slog.NewTextHandler(io.Discard, nil)),
		func(context.Context) ([]schedItem, error) { return items, nil }, check)
	s.clock = clk
	s.jitter = func(time.Duration) time.Duration { return 0 }
	return s
}

func expectRuns(t *testing.T, ch <-chan string, want ...string) {
	t.Helper()
	for i, w := range want {
		select {
		case got := <-ch:
			if got != w {
				t.Fatalf("run %d: got %s, want %s", i, got, w)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("run %d: timeout waiting for %s", i, w)
		}
	}
	select {
	case extra := <-ch:
		t.Fatalf("unexpected extra run %s", extra)
	case <-time.After(20 * time.Millisecond):
	}
}

func TestSchedulerRunsInOrderWithFakeClock(t *testing.T) {
	clk := newFakeClock(t0)
	runs := make(chan string, 100)
	s := newTestScheduler(clk, []schedItem{
		{ID: "c", Interval: 30 * time.Second},
		{ID: "a", Interval: 10 * time.Second},
		{ID: "b", Interval: 20 * time.Second},
	}, func(_ context.Context, id string) { runs <- id })
	s.workers = 1 // sequential: run order == dispatch order

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.run(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	expectRuns(t, runs, "a", "b", "c") // all due at start (jitter 0), ties by id
	clk.waitTimer(t)
	clk.Advance(10 * time.Second)
	expectRuns(t, runs, "a")
	clk.waitTimer(t)
	clk.Advance(10 * time.Second)
	expectRuns(t, runs, "a", "b")
	clk.waitTimer(t)
	clk.Advance(10 * time.Second)
	expectRuns(t, runs, "a", "c")

	// updates: remove a, add d (runs after the change jitter, 0 here)
	s.notify(schedUpdate{ID: "a", Active: false})
	s.notify(schedUpdate{ID: "d", Active: true, Interval: 15 * time.Second})
	expectRuns(t, runs, "d")
	clk.waitTimer(t)
	clk.Advance(10 * time.Second) // t0+40: b due
	expectRuns(t, runs, "b")
	clk.waitTimer(t)
	clk.Advance(5 * time.Second) // t0+45: d due (added at t0+30)
	expectRuns(t, runs, "d")
}

func TestSchedulerBoundsConcurrency(t *testing.T) {
	clk := newFakeClock(t0)
	var items []schedItem
	for _, id := range []string{"m1", "m2", "m3", "m4", "m5", "m6"} {
		items = append(items, schedItem{ID: id, Interval: time.Minute})
	}
	var running, peak atomic.Int32
	release := make(chan struct{})
	finished := make(chan string, 10)
	s := newTestScheduler(clk, items, func(_ context.Context, id string) {
		n := running.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		<-release
		running.Add(-1)
		finished <- id
	})
	s.workers = 2

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.run(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	for range 6 {
		release <- struct{}{}
	}
	got := map[string]bool{}
	for range 6 {
		select {
		case id := <-finished:
			got[id] = true
		case <-time.After(5 * time.Second):
			t.Fatal("checks did not all run")
		}
	}
	if len(got) != 6 {
		t.Fatalf("ran %v", got)
	}
	if p := peak.Load(); p > 2 {
		t.Fatalf("peak concurrency %d exceeds the pool size", p)
	}
}

func TestSchedulerSurvivesPanickingCheck(t *testing.T) {
	clk := newFakeClock(t0)
	runs := make(chan string, 10)
	s := newTestScheduler(clk, []schedItem{{ID: "boom", Interval: 10 * time.Second}, {ID: "fine", Interval: 10 * time.Second}},
		func(_ context.Context, id string) {
			runs <- id
			if id == "boom" {
				panic("checker bug")
			}
		})
	s.workers = 1
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.run(ctx); close(done) }()
	defer func() { cancel(); <-done }()

	expectRuns(t, runs, "boom", "fine")
	clk.waitTimer(t)
	clk.Advance(10 * time.Second)
	expectRuns(t, runs, "boom", "fine")
}

func TestSchedulerNotifyOverflowRequestsResync(t *testing.T) {
	s := newTestScheduler(newFakeClock(t0), nil, func(context.Context, string) {})
	s.updates = make(chan schedUpdate) // nobody reading: the update cannot be queued
	s.notify(schedUpdate{ID: "x", Active: true, Interval: time.Minute})
	if !s.resync.Load() || len(s.resyncC) != 1 {
		t.Fatal("an update that cannot be queued must request a full resync")
	}
}

func TestSchedulerResyncReloadsFromDatabase(t *testing.T) {
	clk := newFakeClock(t0)
	var mu sync.Mutex
	items := []schedItem{{ID: "a", Interval: time.Minute}, {ID: "gone", Interval: time.Minute}}
	runs := make(chan string, 10)
	s := newScheduler(slog.New(slog.NewTextHandler(io.Discard, nil)),
		func(context.Context) ([]schedItem, error) {
			mu.Lock()
			defer mu.Unlock()
			return append([]schedItem(nil), items...), nil
		}, func(_ context.Context, id string) { runs <- id })
	s.clock = clk
	s.jitter = func(time.Duration) time.Duration { return 0 }
	s.workers = 1

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	expectRuns(t, runs, "a", "gone")

	mu.Lock()
	items = []schedItem{{ID: "a", Interval: time.Minute}, {ID: "b", Interval: time.Minute}}
	mu.Unlock()
	s.resync.Store(true)
	s.resyncC <- struct{}{}
	expectRuns(t, runs, "b") // new monitor scheduled; "a" keeps its schedule
	clk.waitTimer(t)
	clk.Advance(time.Minute)
	expectRuns(t, runs, "a", "b") // "gone" was dropped
}
