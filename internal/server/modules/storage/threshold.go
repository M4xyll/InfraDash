package storage

import (
	"sync"

	"github.com/infradash/infradash/internal/server/events"
)

// thresholdHysteresisPct is how far (in percentage points) usage must fall
// below the threshold before a new crossing can alert again, so a pool
// oscillating around its threshold does not flood notifications.
const thresholdHysteresisPct = 2.0

// Kinds of StorageThresholdData.
const (
	kindPool         = "pool"
	kindBackupTarget = "backup_target"
)

// thresholdTracker detects upward threshold crossings (edge-triggered).
// State is in memory only: after a restart, an object already above its
// threshold alerts once more, which is preferable to never alerting for a
// crossing that happened while the server was down.
type thresholdTracker struct {
	mu         sync.Mutex
	hysteresis float64
	above      map[string]bool // keys currently alerted
}

func newThresholdTracker(hysteresis float64) *thresholdTracker {
	return &thresholdTracker{hysteresis: hysteresis, above: map[string]bool{}}
}

// observe records the usage of key and reports whether it just crossed
// above threshold. The caller must hold t.mu.
func (t *thresholdTracker) observe(key string, pct, threshold float64) bool {
	if pct >= threshold {
		if t.above[key] {
			return false
		}
		t.above[key] = true
		return true
	}
	if t.above[key] && pct < threshold-t.hysteresis {
		delete(t.above, key) // re-armed
	}
	return false
}

// evaluate observes every pool (against the global warn threshold) and
// every backup target (against its own threshold) and returns the crossings
// to publish. Objects that disappeared or no longer qualify are forgotten.
func (t *thresholdTracker) evaluate(pools []poolCapacity, targets []targetCapacity, poolWarnPct float64) []events.StorageThresholdData {
	t.mu.Lock()
	defer t.mu.Unlock()

	out := []events.StorageThresholdData{}
	seen := make(map[string]bool, len(pools)+len(targets))
	for _, p := range pools {
		if !p.alertable() {
			continue
		}
		key := kindPool + ":" + p.ID
		seen[key] = true
		pct := percentOf(p.UsedBytes, p.TotalBytes)
		if t.observe(key, pct, poolWarnPct) {
			out = append(out, events.StorageThresholdData{PoolID: p.ID, Name: p.Name, Kind: kindPool, UsagePct: pct})
		}
	}
	for _, x := range targets {
		if x.TotalBytes <= 0 {
			continue
		}
		key := kindBackupTarget + ":" + x.ID
		seen[key] = true
		pct := percentOf(x.UsedBytes, x.TotalBytes)
		if t.observe(key, pct, float64(x.WarnThresholdPct)) {
			out = append(out, events.StorageThresholdData{PoolID: x.ID, Name: x.Name, Kind: kindBackupTarget, UsagePct: pct})
		}
	}
	for key := range t.above {
		if !seen[key] {
			delete(t.above, key)
		}
	}
	return out
}
