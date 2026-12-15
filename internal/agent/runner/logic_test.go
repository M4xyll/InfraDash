package runner

import (
	"testing"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
)

func TestBackoffSequence(t *testing.T) {
	b := newBackoff(func() float64 { return 0.5 }) // no jitter
	want := []time.Duration{1, 2, 4, 8, 16, 32, 60, 60, 60}
	for i, w := range want {
		if got := b.Next(); got != w*time.Second {
			t.Fatalf("attempt %d: %v, want %v", i, got, w*time.Second)
		}
	}
	if b.Failures() != len(want) {
		t.Fatalf("failures = %d", b.Failures())
	}
	b.Reset()
	if got := b.Next(); got != time.Second {
		t.Fatalf("after reset: %v", got)
	}
}

func TestBackoffJitterBounds(t *testing.T) {
	low := newBackoff(func() float64 { return 0 })
	high := newBackoff(func() float64 { return 0.999999 })
	for i := 0; i < 12; i++ {
		l, h := low.Next(), high.Next()
		if l < backoffMin || h > backoffMax || l > h {
			t.Fatalf("attempt %d: low %v high %v", i, l, h)
		}
	}
	// At the cap, jitter stays within [48 s, 60 s].
	if l := low.Next(); l != 48*time.Second {
		t.Fatalf("capped low = %v", l)
	}
}

func TestScheduleLifecycle(t *testing.T) {
	t0 := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	s := newSchedule(300 * time.Second)

	why, due := s.due(t0, time.Time{})
	if !due || why != reasonStartup {
		t.Fatalf("startup: %v %v", why, due)
	}
	s.started(t0)
	if !s.offer(reasonStartup, "h1") {
		t.Fatal("startup inventory must be offered")
	}
	s.sent("h1", t0.Add(time.Second))

	if _, due := s.due(t0.Add(30*time.Second), time.Time{}); due {
		t.Fatal("nothing due 30 s after a collection")
	}
	why, due = s.due(t0.Add(61*time.Second), time.Time{})
	if !due || why != reasonCheck {
		t.Fatalf("check: %v %v", why, due)
	}
	s.started(t0.Add(61 * time.Second))
	if s.offer(reasonCheck, "h1") {
		t.Fatal("an unchanged check must not be offered")
	}
	if !s.offer(reasonCheck, "h2") {
		t.Fatal("a changed check must be offered")
	}

	why, due = s.due(t0.Add(302*time.Second), time.Time{})
	if !due || why != reasonInterval {
		t.Fatalf("interval: %v %v", why, due)
	}
	if !s.offer(reasonInterval, "h1") {
		t.Fatal("interval inventories are always offered")
	}
}

func TestScheduleForcedAndPending(t *testing.T) {
	t0 := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	s := newSchedule(300 * time.Second)
	s.started(t0)
	s.sent("h1", t0)

	s.force(reasonRequested)
	s.force(reasonToggles) // the first reason is kept
	why, due := s.due(t0.Add(time.Second), time.Time{})
	if !due || why != reasonRequested {
		t.Fatalf("forced: %v %v", why, due)
	}

	// A pending (unsent) inventory blocks new collections until it is stale.
	pendingAt := t0.Add(time.Second)
	s.started(pendingAt)
	if _, due := s.due(t0.Add(30*time.Second), pendingAt); due {
		t.Fatal("fresh pending inventory must not trigger a collection")
	}
	why, due = s.due(t0.Add(62*time.Second), pendingAt)
	if !due || why != reasonRefresh {
		t.Fatalf("refresh: %v %v", why, due)
	}

	// A sent inventory satisfies a forced request.
	s.started(t0.Add(65 * time.Second))
	s.force(reasonRequested)
	s.sent("h3", t0.Add(70*time.Second))
	if _, due := s.due(t0.Add(71*time.Second), time.Time{}); due {
		t.Fatal("force not cleared by a delivery")
	}
}

func TestScheduleTooLarge(t *testing.T) {
	t0 := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	s := newSchedule(300 * time.Second)
	s.started(t0)
	s.refusedTooLarge("big", t0)
	if s.offer(reasonCheck, "big") {
		t.Fatal("a refused inventory must not be re-offered by change checks")
	}
	why, due := s.due(t0.Add(61*time.Second), time.Time{})
	if !due || why != reasonCheck {
		t.Fatalf("after refusal: %v %v (interval must wait)", why, due)
	}
	why, _ = s.due(t0.Add(301*time.Second), time.Time{})
	if why != reasonInterval || !s.offer(why, "big") {
		t.Fatal("the interval retries a refused inventory")
	}
}

func TestNormalizeConfig(t *testing.T) {
	got := normalizeConfig(protocol.AgentConfig{ReportIntervalSeconds: 1, InventoryIntervalSeconds: 999999, CollectDocker: true})
	if got.ReportIntervalSeconds != 5 || got.InventoryIntervalSeconds != 86400 || !got.CollectDocker {
		t.Fatalf("clamp: %+v", got)
	}
	got = normalizeConfig(protocol.AgentConfig{})
	if got.ReportIntervalSeconds != protocol.DefaultReportSeconds || got.InventoryIntervalSeconds != protocol.DefaultInventorySecs {
		t.Fatalf("defaults: %+v", got)
	}
	if !isEmptyConfig(protocol.AgentConfig{CollectDocker: true}) || isEmptyConfig(protocol.AgentConfig{ReportIntervalSeconds: 10}) {
		t.Fatal("isEmptyConfig")
	}
}
