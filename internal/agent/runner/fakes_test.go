package runner

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/M4xyll/InfraDash/internal/agent/collector"
	"github.com/M4xyll/InfraDash/pkg/protocol"
)

// fakeClock is a manual clock. Tests wait for the runner to block on After,
// inspect the requested delay, then Advance.
type fakeClock struct {
	mu      sync.Mutex
	now     time.Time
	waiters []fakeWaiter
	delays  []time.Duration // every After request, in order
}

type fakeWaiter struct {
	at time.Time
	ch chan time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch := make(chan time.Time, 1)
	c.delays = append(c.delays, d)
	if d <= 0 {
		ch <- c.now
		return ch
	}
	c.waiters = append(c.waiters, fakeWaiter{at: c.now.Add(d), ch: ch})
	return ch
}

// Advance moves time forward and fires the due waiters.
func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	kept := c.waiters[:0]
	for _, w := range c.waiters {
		if !w.at.After(c.now) {
			w.ch <- c.now
			continue
		}
		kept = append(kept, w)
	}
	c.waiters = kept
}

// waitAfter blocks until the runner made its n-th After call and returns the
// delay it asked for.
func (c *fakeClock) waitAfter(t *testing.T, n int) time.Duration {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		c.mu.Lock()
		if len(c.delays) >= n {
			d := c.delays[n-1]
			c.mu.Unlock()
			return d
		}
		c.mu.Unlock()
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for After call #%d", n)
		}
		time.Sleep(time.Millisecond)
	}
}

// fakeTransport records reports and answers with respond.
type fakeTransport struct {
	mu      sync.Mutex
	reports []protocol.Report
	got     chan protocol.Report
	respond func(n int, rep protocol.Report) (*protocol.ReportResponse, error)
}

func newFakeTransport(respond func(n int, rep protocol.Report) (*protocol.ReportResponse, error)) *fakeTransport {
	if respond == nil {
		respond = okResponse
	}
	return &fakeTransport{got: make(chan protocol.Report, 100), respond: respond}
}

func okResponse(int, protocol.Report) (*protocol.ReportResponse, error) {
	return &protocol.ReportResponse{Config: protocol.DefaultConfig}, nil
}

func (f *fakeTransport) Report(_ context.Context, rep *protocol.Report) (*protocol.ReportResponse, error) {
	copied := *rep // the runner may clear Inventory and resend the same report
	f.mu.Lock()
	f.reports = append(f.reports, copied)
	n := len(f.reports)
	f.mu.Unlock()
	f.got <- copied
	return f.respond(n, copied)
}

// next returns the next report sent.
func (f *fakeTransport) next(t *testing.T) protocol.Report {
	t.Helper()
	select {
	case r := <-f.got:
		return r
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for a report")
		return protocol.Report{}
	}
}

// fakeCollector returns canned samples; the inventory hash is settable.
type fakeCollector struct {
	mu        sync.Mutex
	hash      string
	invCalls  int
	invToggle []collector.Toggles
}

func (f *fakeCollector) setHash(h string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hash = h
}

func (f *fakeCollector) inventoryCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.invCalls
}

func (f *fakeCollector) Prime(context.Context, collector.Toggles) {}

func (f *fakeCollector) Live(context.Context, collector.Toggles) *collector.LiveSample {
	return &collector.LiveSample{
		At:           time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC),
		Metrics:      protocol.HostMetrics{CPUPercent: 12.5, MemoryTotal: 1 << 30},
		Guests:       []protocol.GuestReport{},
		Capabilities: []string{protocol.CapDocker},
	}
}

func (f *fakeCollector) Inventory(_ context.Context, t collector.Toggles) *collector.InventorySample {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.invCalls++
	f.invToggle = append(f.invToggle, t)
	return &collector.InventorySample{
		Inventory: &protocol.Inventory{Host: protocol.HostInfo{Hostname: "host-" + f.hash}},
		Hash:      f.hash,
	}
}

func (f *fakeCollector) RunSmartTests(context.Context, []protocol.SmartTestRequest) {}

// harness runs a Runner in the background.
type harness struct {
	r      *Runner
	clock  *fakeClock
	tr     *fakeTransport
	col    *fakeCollector
	cancel context.CancelFunc
	done   chan error
	calls  int // After calls consumed so far
}

func startRunner(t *testing.T, tr *fakeTransport, mutate func(*Options)) *harness {
	t.Helper()
	h := &harness{clock: newFakeClock(), tr: tr, col: &fakeCollector{hash: "h1"}, done: make(chan error, 1)}
	o := Options{
		Collector: h.col, Transport: tr, Clock: h.clock, Rand: func() float64 { return 0.5 },
		Version: "1.2.3", AgentID: "agent-1", ServerURL: "https://dash.example.com",
	}
	if mutate != nil {
		mutate(&o)
	}
	r, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	h.r = r
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel = cancel
	go func() { h.done <- r.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-h.done:
		case <-time.After(5 * time.Second):
			t.Error("runner did not stop")
		}
	})

	// Startup: the prime delay and the startup timeout are requested first;
	// the loop then waits for the startup inventory (a real goroutine) and the
	// prime delay before the first report.
	if d := h.waitDelay(t); d != time.Second {
		t.Fatalf("prime delay = %v", d)
	}
	h.waitDelay(t) // startup timeout
	h.clock.Advance(time.Second)
	return h
}

// waitDelay returns the next delay the runner waits for.
func (h *harness) waitDelay(t *testing.T) time.Duration {
	t.Helper()
	h.calls++
	return h.clock.waitAfter(t, h.calls)
}

// waitInventoryReady waits until a background collection posted its result.
func (h *harness) waitInventoryReady(t *testing.T, calls int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for h.col.inventoryCalls() < calls || len(h.r.invResults) == 0 {
		if time.Now().After(deadline) {
			t.Fatalf("inventory #%d never became ready", calls)
		}
		time.Sleep(time.Millisecond)
	}
}

// tick waits for the runner to block, checks the delay, advances the clock
// and returns the resulting report.
func (h *harness) tick(t *testing.T, wantDelay time.Duration) protocol.Report {
	t.Helper()
	if d := h.waitDelay(t); d != wantDelay {
		t.Fatalf("runner waits %v, want %v", d, wantDelay)
	}
	h.clock.Advance(wantDelay)
	return h.tr.next(t)
}
