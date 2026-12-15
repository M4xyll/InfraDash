package telemetry

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/config"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/settings"
)

func TestRunJobSurvivesPanicsAndErrors(t *testing.T) {
	m := newModule(&core.Deps{Config: &config.Config{}, Settings: new(settings.Store)}, nil)
	m.runJob(context.Background(), "panicky", time.Second, func(context.Context) error { panic("boom") })
	m.runJob(context.Background(), "failing", time.Second, func(context.Context) error { return errors.New("nope") })

	var deadline bool
	m.runJob(context.Background(), "timed", 50*time.Millisecond, func(ctx context.Context) error {
		_, deadline = ctx.Deadline()
		return nil
	})
	if !deadline {
		t.Fatal("job context has no timeout")
	}
}

func TestEveryRunsUntilCancelled(t *testing.T) {
	m := newModule(&core.Deps{Config: &config.Config{}, Settings: new(settings.Store)}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	var runs atomic.Int32
	m.every(ctx, "tick", 0, 5*time.Millisecond, time.Second, func(context.Context) error {
		if runs.Add(1) == 2 {
			panic("a panic must not stop the schedule")
		}
		return nil
	})
	deadline := time.Now().Add(2 * time.Second)
	for runs.Load() < 4 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if runs.Load() < 4 {
		t.Fatalf("only %d runs", runs.Load())
	}
	cancel()
	time.Sleep(20 * time.Millisecond)
	stopped := runs.Load()
	time.Sleep(50 * time.Millisecond)
	if runs.Load() != stopped {
		t.Fatal("job still running after cancellation")
	}
}

func TestStartInitialisesWatcher(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := h.mod.Start(ctx); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		h.mod.conns.mu.Lock()
		ready := h.mod.conns.ready
		h.mod.conns.mu.Unlock()
		if ready {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("connection watcher not initialised after Start")
}
