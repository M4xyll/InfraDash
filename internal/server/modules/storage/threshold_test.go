package storage

import (
	"testing"

	"github.com/infradash/infradash/internal/server/events"
)

func TestThresholdObserveEdgeTriggered(t *testing.T) {
	tr := newThresholdTracker(thresholdHysteresisPct)
	steps := []struct {
		pct   float64
		alert bool
	}{
		{50, false},
		{84.99, false},
		{85, true},  // crosses (inclusive)
		{95, false}, // still above: no repeat
		{84, false}, // below, but within hysteresis: stays alerted
		{86, false}, // back above without re-arming: no repeat
		{83, false}, // exactly threshold-2: not below it, still alerted
		{90, false},
		{82.99, false}, // below threshold-2: re-armed
		{85.5, true},   // new crossing alerts again
	}
	for i, s := range steps {
		tr.mu.Lock()
		got := tr.observe("pool:x", s.pct, 85)
		tr.mu.Unlock()
		if got != s.alert {
			t.Fatalf("step %d (%.2f%%): alert=%v, want %v", i, s.pct, got, s.alert)
		}
	}
}

func TestThresholdFirstObservationAboveAlerts(t *testing.T) {
	tr := newThresholdTracker(thresholdHysteresisPct)
	tr.mu.Lock()
	defer tr.mu.Unlock()
	if !tr.observe("k", 99, 85) {
		t.Fatal("an object already above its threshold at start-up must alert once")
	}
	if tr.observe("k", 99, 85) {
		t.Fatal("second observation must not alert")
	}
}

func TestThresholdEvaluate(t *testing.T) {
	tr := newThresholdTracker(thresholdHysteresisPct)
	pools := []poolCapacity{
		{ID: "p1", Name: "full", TotalBytes: 100, UsedBytes: 90, Enabled: true},
		{ID: "p2", Name: "ok", TotalBytes: 100, UsedBytes: 10, Enabled: true},
		{ID: "p3", Name: "disabled", TotalBytes: 100, UsedBytes: 99, Enabled: false},
		{ID: "p4", Name: "unknown", TotalBytes: 0, UsedBytes: 99, Enabled: true},
	}
	targets := []targetCapacity{
		// Targets use their own threshold, not the global one.
		{ID: "t1", Name: "pbs", TotalBytes: 100, UsedBytes: 60, WarnThresholdPct: 50},
		{ID: "t2", Name: "box", TotalBytes: 100, UsedBytes: 80, WarnThresholdPct: 95},
		{ID: "t3", Name: "empty", TotalBytes: 0, UsedBytes: 0, WarnThresholdPct: 1},
	}
	got := tr.evaluate(pools, targets, 85)
	want := []events.StorageThresholdData{
		{PoolID: "p1", Name: "full", Kind: kindPool, UsagePct: 90},
		{PoolID: "t1", Name: "pbs", Kind: kindBackupTarget, UsagePct: 60},
	}
	if len(got) != len(want) {
		t.Fatalf("events %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("event %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if again := tr.evaluate(pools, targets, 85); len(again) != 0 {
		t.Fatalf("steady state must be silent: %+v", again)
	}

	// A pool and a target sharing an id do not share state.
	if ev := tr.evaluate(nil, []targetCapacity{{ID: "p1", Name: "same-id", TotalBytes: 10, UsedBytes: 9, WarnThresholdPct: 80}}, 85); len(ev) != 1 {
		t.Fatalf("keys must be namespaced by kind: %+v", ev)
	}

	// Pools that disappear (or get disabled) are forgotten: when they come
	// back above the threshold they alert again.
	tr.evaluate(nil, nil, 85)
	if len(tr.above) != 0 {
		t.Fatalf("state not pruned: %v", tr.above)
	}
	if ev := tr.evaluate(pools[:1], nil, 85); len(ev) != 1 {
		t.Fatalf("returning pool must alert again: %+v", ev)
	}

	// Raising the global threshold re-arms once usage is clearly below it.
	if ev := tr.evaluate(pools[:1], nil, 95); len(ev) != 0 {
		t.Fatalf("no alert below the new threshold: %+v", ev)
	}
	if ev := tr.evaluate(pools[:1], nil, 89); len(ev) != 1 {
		t.Fatalf("re-armed pool must alert on the next crossing: %+v", ev)
	}
}
