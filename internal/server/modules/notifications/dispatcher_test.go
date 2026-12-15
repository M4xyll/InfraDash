package notifications

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/events"
)

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func rtChannel(id string, evs ...string) *runtimeChannel {
	ch := &runtimeChannel{ID: id, Type: TypeWebhook, Events: map[string]bool{}}
	for _, e := range evs {
		ch.Events[e] = true
	}
	return ch
}

func newTestDispatcher(clk *fakeClock, chans ...*runtimeChannel) *dispatcher {
	d := newDispatcher(quietLog(), clk.Now)
	d.channels = func(context.Context) ([]*runtimeChannel, error) { return chans, nil }
	d.translate = func(ctx context.Context, ev events.Event) (*Message, bool) { return translate(ctx, ev, nil) }
	return d
}

// drain returns the queued jobs of every worker queue.
func drain(d *dispatcher) []job {
	var out []job
	for _, q := range d.queues {
		for len(q) > 0 {
			out = append(out, <-q)
		}
	}
	return out
}

func statusEvent(assetID, from, to string) events.Event {
	return events.Event{Type: events.AssetStatusChanged, At: testAt,
		Data: events.AssetStatusChangedData{AssetID: assetID, Name: assetID, From: from, To: to}}
}

func TestDispatcherRoutesToSubscribedChannels(t *testing.T) {
	clk := newFakeClock()
	all := rtChannel("all", notificationEvents...)
	downOnly := rtChannel("down-only", EventAssetDown)
	d := newTestDispatcher(clk, all, downOnly)
	ctx := context.Background()

	d.handle(ctx, statusEvent("a", "up", "down"))
	d.handle(ctx, statusEvent("a", "down", "up"))
	d.handle(ctx, statusEvent("a", "unknown", "maintenance")) // ignored
	jobs := drain(d)
	got := map[string][]string{}
	for _, j := range jobs {
		got[j.ch.ID] = append(got[j.ch.ID], j.msg.Event)
	}
	if len(got["all"]) != 2 || got["all"][0] != EventAssetDown || got["all"][1] != EventAssetUp {
		t.Fatalf("all: %v", got["all"])
	}
	if len(got["down-only"]) != 1 || got["down-only"][0] != EventAssetDown {
		t.Fatalf("down-only: %v", got["down-only"])
	}
}

func TestDispatcherDampsAndReleasesLater(t *testing.T) {
	clk := newFakeClock()
	d := newTestDispatcher(clk, rtChannel("c", notificationEvents...))
	ctx := context.Background()
	d.handle(ctx, statusEvent("a", "up", "down"))
	clk.Advance(5 * time.Second)
	d.handle(ctx, statusEvent("a", "down", "up"))
	clk.Advance(5 * time.Second)
	d.handle(ctx, statusEvent("a", "up", "down")) // flap: held back
	if n := len(drain(d)); n != 2 {
		t.Fatalf("expected 2 immediate jobs, got %d", n)
	}
	clk.Advance(30 * time.Second)
	d.flush(ctx)
	if n := len(drain(d)); n != 0 {
		t.Fatalf("released too early (%d)", n)
	}
	clk.Advance(20 * time.Second) // 60 s after the first down
	d.flush(ctx)
	jobs := drain(d)
	if len(jobs) != 1 || jobs[0].msg.Event != EventAssetDown {
		t.Fatalf("expected the final down state, got %d jobs", len(jobs))
	}
}

func TestDispatcherAggregatesBursts(t *testing.T) {
	clk := newFakeClock()
	d := newTestDispatcher(clk, rtChannel("c", notificationEvents...))
	ctx := context.Background()
	for i := 0; i < 30; i++ {
		d.handle(ctx, statusEvent("asset-"+string(rune('A'+i)), "up", "down"))
	}
	if n := len(drain(d)); n != burstThreshold {
		t.Fatalf("expected %d individual jobs, got %d", burstThreshold, n)
	}
	clk.Advance(burstWindow)
	d.flush(ctx)
	jobs := drain(d)
	if len(jobs) != 1 || jobs[0].msg.Event != eventSummary || jobs[0].msg.Data.(summaryData).Count != 20 {
		t.Fatalf("expected one summary of 20, got %d jobs", len(jobs))
	}
}

func TestDispatcherDropsWhenQueueFull(t *testing.T) {
	clk := newFakeClock()
	ch := rtChannel("c", notificationEvents...)
	d := newTestDispatcher(clk, ch)
	capacity := queueCapacity / workerCount
	for i := 0; i < capacity+5; i++ {
		d.enqueue(job{ch: ch, msg: &Message{Event: eventTest}})
	}
	if d.dropped.Load() != 5 {
		t.Fatalf("dropped %d, want 5", d.dropped.Load())
	}
	if n := len(drain(d)); n != capacity {
		t.Fatalf("queued %d, want %d", n, capacity)
	}
}

func TestDispatcherRunsDeliversAndSurvivesPanics(t *testing.T) {
	clk := newFakeClock()
	d := newTestDispatcher(clk, rtChannel("c", notificationEvents...))
	delivered := make(chan *Message, 4)
	d.deliver = func(_ context.Context, j job) {
		if j.msg.Title == "boom is DOWN" {
			panic("delivery bug")
		}
		delivered <- j.msg
	}
	translateOK := d.translate
	d.translate = func(ctx context.Context, ev events.Event) (*Message, bool) {
		if ev.Type == "explode" {
			panic("translate bug")
		}
		return translateOK(ctx, ev)
	}
	ctx, cancel := context.WithCancel(context.Background())
	sub := make(chan events.Event, 8)
	stopped := make(chan struct{})
	d.start(ctx, sub, func() { close(stopped) })

	sub <- events.Event{Type: "explode"}
	sub <- statusEvent("boom", "up", "down")
	sub <- statusEvent("web-01", "up", "down")
	select {
	case m := <-delivered:
		if m.Title != "web-01 is DOWN" {
			t.Fatalf("delivered %q", m.Title)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no delivery: a panic stopped the dispatcher")
	}
	cancel()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("dispatcher loop did not stop on context cancellation")
	}
}
