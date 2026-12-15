package monitoring

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/events"
)

// TestStartedModule runs the real background loops: a monitor created
// through the API is scheduled, checked, and its asset's status follows.
func TestStartedModule(t *testing.T) {
	h := newHarness(t)
	srv := h.insertAsset("server", "srv", nil, "")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := h.mod.Start(ctx); err != nil {
		t.Fatal(err)
	}
	sub := h.subscribe(events.AssetStatusChanged)

	mon := h.createMonitor(map[string]any{"name": "web", "type": "http", "target": "https://example.com",
		"asset_id": srv, "interval_seconds": 10, "failure_threshold": 1})

	waitFor(t, 10*time.Second, func() bool {
		var status string
		h.scalar(&status, `SELECT status FROM assets WHERE id = $1`, srv)
		return status == assetUp
	})
	var got Monitor
	h.admin.Do(http.MethodGet, "/api/v1/monitors/"+mon.ID, nil).Expect(t, http.StatusOK).JSON(t, &got)
	if got.Status != statusUp || got.LastCheckedAt == nil {
		t.Fatalf("monitor not checked by the scheduler: %+v", got)
	}
	evs := drain(sub)
	if len(evs) == 0 || evs[0].Data.(events.AssetStatusChangedData).To != assetUp {
		t.Fatalf("asset events %+v", evs)
	}

	// a failing check on update (rescheduled right away) brings the asset down
	h.checker(typeHTTP).push(checkOutcome{Error: "boom"})
	h.admin.Do(http.MethodPatch, "/api/v1/monitors/"+mon.ID, map[string]any{"name": "web2"}).Expect(t, http.StatusOK)
	waitFor(t, 10*time.Second, func() bool {
		var status string
		h.scalar(&status, `SELECT status FROM assets WHERE id = $1`, srv)
		return status == assetDown
	})

	// pausing removes the monitor's signal: the asset becomes unknown
	h.admin.Do(http.MethodPatch, "/api/v1/monitors/"+mon.ID, map[string]any{"enabled": false}).Expect(t, http.StatusOK)
	waitFor(t, 10*time.Second, func() bool {
		var status string
		h.scalar(&status, `SELECT status FROM assets WHERE id = $1`, srv)
		return status == assetUnknown
	})
	cancel()
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("condition not met before timeout")
}
