package storage

import (
	"context"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/events"
)

// TestWatcherThresholdEvents runs the watcher against a database: a pool and
// a backup target crossing their thresholds publish storage.threshold once.
func TestWatcherThresholdEvents(t *testing.T) {
	pool := authtest.NewDB(t)
	deps := authtest.NewDeps(t, pool)
	m, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	sub := deps.Bus.Subscribe("test", 16, events.StorageThreshold)
	defer sub.Close()
	ctx := context.Background()

	var poolID, targetID string
	if err := pool.QueryRow(ctx, `INSERT INTO storage_pools (name, type, total_bytes, used_bytes)
	        VALUES ('tank', 'zfs', 100, 50) RETURNING id`).Scan(&poolID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO backup_targets (name, type, total_bytes, used_bytes, warn_threshold_pct)
	        VALUES ('pbs', 'pbs', 100, 10, 50) RETURNING id`).Scan(&targetID); err != nil {
		t.Fatal(err)
	}
	drain := func() []events.StorageThresholdData {
		var out []events.StorageThresholdData
		for {
			select {
			case ev := <-sub.C:
				out = append(out, ev.Data.(events.StorageThresholdData))
			default:
				return out
			}
		}
	}
	check := func() []events.StorageThresholdData {
		t.Helper()
		if err := m.safeCheckThresholds(ctx); err != nil {
			t.Fatal(err)
		}
		return drain()
	}

	if got := check(); len(got) != 0 {
		t.Fatalf("below thresholds: %+v", got)
	}
	// Pool crosses the global 85% default; target crosses its own 50%.
	if _, err := pool.Exec(ctx, `UPDATE storage_pools SET used_bytes = 90 WHERE id = $1`, poolID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE backup_targets SET used_bytes = 55 WHERE id = $1`, targetID); err != nil {
		t.Fatal(err)
	}
	got := check()
	if len(got) != 2 {
		t.Fatalf("crossings: %+v", got)
	}
	want := map[string]events.StorageThresholdData{
		kindPool:         {PoolID: poolID, Name: "tank", Kind: kindPool, UsagePct: 90},
		kindBackupTarget: {PoolID: targetID, Name: "pbs", Kind: kindBackupTarget, UsagePct: 55},
	}
	for _, ev := range got {
		if ev != want[ev.Kind] {
			t.Errorf("event %+v, want %+v", ev, want[ev.Kind])
		}
	}
	if got := check(); len(got) != 0 {
		t.Fatalf("edge-triggered: no repeat while above: %+v", got)
	}

	// Drop below threshold-2, then cross again: one new event.
	if _, err := pool.Exec(ctx, `UPDATE storage_pools SET used_bytes = 80 WHERE id = $1`, poolID); err != nil {
		t.Fatal(err)
	}
	check()
	if _, err := pool.Exec(ctx, `UPDATE storage_pools SET used_bytes = 86 WHERE id = $1`, poolID); err != nil {
		t.Fatal(err)
	}
	if got := check(); len(got) != 1 || got[0].PoolID != poolID {
		t.Fatalf("re-armed crossing: %+v", got)
	}
}

// TestWatcherLoopStops checks the background loop publishes and stops with
// its context.
func TestWatcherLoopStops(t *testing.T) {
	pool := authtest.NewDB(t)
	deps := authtest.NewDeps(t, pool)
	m, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	m.watchInterval = 20 * time.Millisecond
	sub := deps.Bus.Subscribe("test", 16, events.StorageThreshold)
	defer sub.Close()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO storage_pools (name, type, total_bytes, used_bytes) VALUES ('full', 'dir', 10, 10)`); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		m.runWatcher(ctx)
		close(done)
	}()
	select {
	case ev := <-sub.C:
		if ev.Data.(events.StorageThresholdData).Name != "full" {
			t.Fatalf("event %+v", ev)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("watcher did not publish")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("watcher did not stop")
	}
}
