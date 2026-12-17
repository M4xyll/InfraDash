package monitoring

import (
	"context"
	"net/http"
	"testing"
	"time"
)

// windowCoveringNow returns a start_minute whose [start, start+duration)
// covers now (UTC) without wrapping past midnight (tests run in the 09:00
// range at the earliest; the window is 10 minutes long).
func windowCoveringNow(t *testing.T) (int, int) {
	t.Helper()
	now := time.Now().UTC()
	start := now.Hour()*60 + now.Minute() - 5
	if start < 0 {
		t.Skip("too close to midnight UTC for a non-wrapping test window")
	}
	return start, 10
}

func TestMaintenanceWindows(t *testing.T) {
	h := newHarness(t)
	asset := h.insertAsset("server", "srv-win", nil, "")

	start, dur := windowCoveringNow(t)
	var w MaintenanceWindow
	h.admin.Do(http.MethodPost, "/api/v1/maintenance-windows", map[string]any{
		"asset_id": asset, "name": "Patch tuesdays", "weekdays": []int{int(time.Now().UTC().Weekday())},
		"start_minute": start, "duration_minutes": dur,
	}).Expect(t, http.StatusCreated).JSON(t, &w)
	if w.Name != "Patch tuesdays" || w.Enabled != true || w.StartMinute != start ||
		w.DurationMinutes != dur || len(w.Weekdays) != 1 || w.Asset.ID != asset {
		t.Fatalf("created window = %+v", w)
	}
	if len(w.Weekdays) != 1 || w.Weekdays[0] != int(time.Now().UTC().Weekday()) {
		t.Fatalf("weekdays = %v", w.Weekdays)
	}

	// The list is asset-scoped.
	res := h.admin.Do(http.MethodGet, "/api/v1/maintenance-windows?asset_id="+asset, nil).Expect(t, http.StatusOK)
	var got struct {
		Items []MaintenanceWindow `json:"items"`
	}
	res.JSON(t, &got)
	if len(got.Items) != 1 || got.Items[0].ID != w.ID {
		t.Fatalf("list = %+v", got.Items)
	}
	other := h.insertAsset("server", "srv-other", nil, "")
	res = h.admin.Do(http.MethodGet, "/api/v1/maintenance-windows?asset_id="+other, nil).Expect(t, http.StatusOK)
	res.JSON(t, &got)
	if len(got.Items) != 0 {
		t.Fatalf("scoped list = %+v", got.Items)
	}

	// Validation errors.
	h.admin.Do(http.MethodPost, "/api/v1/maintenance-windows", map[string]any{
		"asset_id": asset, "name": "bad", "weekdays": []int{7}, "start_minute": start,
	}).Expect(t, http.StatusUnprocessableEntity)
	h.admin.Do(http.MethodPost, "/api/v1/maintenance-windows", map[string]any{
		"asset_id": asset, "name": "bad", "weekdays": []int{1}, "start_minute": 1500,
	}).Expect(t, http.StatusUnprocessableEntity)
	h.admin.Do(http.MethodPost, "/api/v1/maintenance-windows", map[string]any{
		"asset_id": "00000000-0000-0000-0000-000000000000", "name": "bad", "start_minute": start,
	}).Expect(t, http.StatusUnprocessableEntity)

	// PATCH: disable the window.
	h.admin.Do(http.MethodPatch, "/api/v1/maintenance-windows/"+w.ID, map[string]any{"enabled": false}).
		Expect(t, http.StatusOK).JSON(t, &w)
	if w.Enabled {
		t.Fatalf("patched window = %+v", w)
	}
	h.admin.Do(http.MethodPatch, "/api/v1/maintenance-windows/"+w.ID, map[string]any{"name": "  "}).
		Expect(t, http.StatusUnprocessableEntity)

	// While disabled the engine ignores it; enabling it moves the asset to
	// maintenance with the window reason.
	h.exec(`UPDATE assets SET status = 'unknown', status_reason = 'no signal' WHERE id = $1`, asset)
	if _, err := h.mod.evaluateAssets(context.Background()); err != nil {
		t.Fatal(err)
	}
	var status, reason string
	h.scalar(&status, `SELECT status FROM assets WHERE id = $1`, asset)
	if status != assetUnknown {
		t.Fatalf("disabled window: status = %s, want unknown", status)
	}
	h.admin.Do(http.MethodPatch, "/api/v1/maintenance-windows/"+w.ID, map[string]any{"enabled": true}).
		Expect(t, http.StatusOK)
	if _, err := h.mod.evaluateAssets(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.scalar(&status, `SELECT status FROM assets WHERE id = $1`, asset)
	h.scalar(&reason, `SELECT status_reason FROM assets WHERE id = $1`, asset)
	if status != assetMaintenance || reason != "maintenance window" {
		t.Fatalf("active window: status = %s (%s), want maintenance (maintenance window)", status, reason)
	}

	// DELETE removes the window and a new pass restores the real status.
	h.admin.Do(http.MethodDelete, "/api/v1/maintenance-windows/"+w.ID, nil).Expect(t, http.StatusNoContent)
	if _, err := h.mod.evaluateAssets(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.scalar(&status, `SELECT status FROM assets WHERE id = $1`, asset)
	if status != assetUnknown {
		t.Fatalf("after delete: status = %s, want unknown", status)
	}
	h.admin.Do(http.MethodDelete, "/api/v1/maintenance-windows/"+w.ID, nil).Expect(t, http.StatusNotFound)
}
