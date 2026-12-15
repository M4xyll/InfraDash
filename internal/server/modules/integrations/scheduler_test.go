package integrations

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/apitypes"
)

func discardLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// fakeSync counts runs and the maximum number of concurrent runs per id.
type fakeSync struct {
	flights  *flightGroup
	duration time.Duration
	mu       sync.Mutex
	active   map[string]int
	maxSeen  int
	runs     map[string]int
	skipped  atomic.Int64
}

func newFakeSync(d time.Duration) *fakeSync {
	return &fakeSync{flights: newFlightGroup(), duration: d, active: map[string]int{}, runs: map[string]int{}}
}

func (f *fakeSync) trigger(id string) bool {
	_, started := f.flights.start(id, func() apitypes.OKMessage {
		f.mu.Lock()
		f.active[id]++
		f.runs[id]++
		f.maxSeen = max(f.maxSeen, f.active[id])
		f.mu.Unlock()
		time.Sleep(f.duration)
		f.mu.Lock()
		f.active[id]--
		f.mu.Unlock()
		return apitypes.OKMessage{OK: true}
	})
	if !started {
		f.skipped.Add(1)
	}
	return started
}

func (f *fakeSync) count(id string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.runs[id]
}

// staticLoad returns a loader serving whatever items currently holds.
type staticLoad struct {
	mu    sync.Mutex
	items []schedItem
	calls int
}

func (l *staticLoad) load(context.Context) ([]schedItem, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls++
	return append([]schedItem(nil), l.items...), nil
}

func (l *staticLoad) set(items ...schedItem) {
	l.mu.Lock()
	l.items = items
	l.mu.Unlock()
}

func startScheduler(t *testing.T, load func(context.Context) ([]schedItem, error), trigger func(string) bool) (*scheduler, context.CancelFunc) {
	t.Helper()
	s := newScheduler(load, trigger, discardLog())
	s.delay = func(time.Duration) time.Duration { return 0 }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.run(ctx); close(done) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("scheduler did not stop on context cancellation")
		}
	})
	return s, cancel
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestSchedulerRunsPeriodicallyWithoutOverlap(t *testing.T) {
	// Runs take longer than the interval: ticks during a run are skipped.
	fs := newFakeSync(60 * time.Millisecond)
	l := &staticLoad{items: []schedItem{{ID: "a", Interval: 20 * time.Millisecond}, {ID: "b", Interval: 20 * time.Millisecond}}}
	startScheduler(t, l.load, fs.trigger)
	waitFor(t, "several runs", func() bool { return fs.count("a") >= 4 && fs.count("b") >= 4 })
	fs.mu.Lock()
	maxSeen := fs.maxSeen
	fs.mu.Unlock()
	if maxSeen != 1 {
		t.Fatalf("runs of the same integration overlapped (max %d concurrent)", maxSeen)
	}
	if fs.skipped.Load() == 0 {
		t.Fatal("expected ticks to be skipped while a run was in flight")
	}
}

func TestSchedulerReload(t *testing.T) {
	fs := newFakeSync(0)
	v1 := time.Unix(1000, 0)
	l := &staticLoad{items: []schedItem{{ID: "a", Interval: time.Hour, Version: v1}}}
	s, _ := startScheduler(t, l.load, fs.trigger)
	waitFor(t, "first run", func() bool { return fs.count("a") == 1 })

	// An unchanged item keeps its slot (no extra run on reload).
	s.reload()
	waitFor(t, "reload", func() bool { l.mu.Lock(); defer l.mu.Unlock(); return l.calls >= 2 })
	time.Sleep(30 * time.Millisecond)
	if n := fs.count("a"); n != 1 {
		t.Fatalf("unchanged integration re-ran: %d runs", n)
	}

	// Edited (new version) and new integrations run soon.
	l.set(schedItem{ID: "a", Interval: time.Hour, Version: v1.Add(time.Second)}, schedItem{ID: "b", Interval: time.Hour})
	s.reload()
	waitFor(t, "edited and new runs", func() bool { return fs.count("a") == 2 && fs.count("b") == 1 })

	// Removed integrations stop running.
	l.set()
	s.reload()
	waitFor(t, "reload", func() bool { l.mu.Lock(); defer l.mu.Unlock(); return l.calls >= 4 })
	fs.flights.waitIdle()
	st := &schedState{entries: map[string]*schedEntry{"a": {}}}
	if !s.apply(context.Background(), st, time.Now()) || len(st.entries) != 0 {
		t.Fatalf("removed integration kept: %v", st.entries)
	}
}

func TestSchedulerSurvivesLoadFailuresAndPanics(t *testing.T) {
	fs := newFakeSync(0)
	var calls atomic.Int64
	load := func(context.Context) ([]schedItem, error) {
		switch calls.Add(1) {
		case 1:
			panic("boom")
		case 2:
			return nil, errors.New("database down")
		}
		return []schedItem{{ID: "a", Interval: time.Hour}}, nil
	}
	s, _ := startScheduler(t, load, fs.trigger)
	// The panic backs off for a second; the failed load is retried at the
	// next refresh, which a reload request brings forward.
	waitFor(t, "load after panic", func() bool { return calls.Load() >= 2 })
	s.reload()
	waitFor(t, "run after recovery", func() bool { return fs.count("a") == 1 })
}

func TestJittered(t *testing.T) {
	lo := jittered(time.Minute, func(time.Duration) time.Duration { return 0 })
	hi := jittered(time.Minute, func(m time.Duration) time.Duration { return m - 1 })
	if lo < 54*time.Second || hi > 66*time.Second || lo > hi {
		t.Fatalf("jitter out of ±10%%: %v %v", lo, hi)
	}
	if got := randomDelay(0); got != 0 {
		t.Fatalf("randomDelay(0) = %v", got)
	}
	if got := syncTimeout(15); got != 15*time.Second {
		t.Fatalf("syncTimeout(15) = %v", got)
	}
	if got := syncTimeout(3600); got != maxSyncTimeout {
		t.Fatalf("syncTimeout(3600) = %v", got)
	}
}

func TestFlightGroupSingleFlight(t *testing.T) {
	g := newFlightGroup()
	release := make(chan struct{})
	var runs atomic.Int64
	fn := func() apitypes.OKMessage {
		runs.Add(1)
		<-release
		return apitypes.OKMessage{OK: true, Message: "done"}
	}
	c1, started1 := g.start("a", fn)
	c2, started2 := g.start("a", fn)
	if !started1 || started2 || c1 != c2 || !g.running("a") {
		t.Fatalf("second start must join the first: %v %v", started1, started2)
	}
	// Another integration is independent.
	c3, started3 := g.start("b", func() apitypes.OKMessage { return apitypes.OKMessage{Message: "b"} })
	if !started3 {
		t.Fatal("other key blocked")
	}
	if res, err := c3.wait(context.Background()); err != nil || res.Message != "b" {
		t.Fatalf("other key result %v %v", res, err)
	}
	// A waiter whose context ends gives up; the run goes on.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c2.wait(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled wait: %v", err)
	}
	close(release)
	r1, err1 := c1.wait(context.Background())
	r2, err2 := c2.wait(context.Background())
	if err1 != nil || err2 != nil || r1.Message != r2.Message || r1.Message != "done" || !r2.OK {
		t.Fatalf("results %v %v %v %v", r1, r2, err1, err2)
	}
	g.waitIdle()
	if runs.Load() != 1 || g.running("a") {
		t.Fatalf("runs=%d running=%v", runs.Load(), g.running("a"))
	}
	if _, started := g.start("a", fn); !started {
		t.Fatal("a finished run must not block the next one")
	}
	g.waitIdle()
}
