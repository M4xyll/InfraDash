package monitoring

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestMonitorUptime(t *testing.T) {
	h := newHarness(t)
	h.insertAsset("server", "srv", nil, "")
	mon := h.createMonitor(map[string]any{"name": "api", "type": "http", "target": "https://api.example.com"})

	// Three UTC days of results: yesterday all ok, the day before partial,
	// two days ago all down. 100 results per day: at a 30 s interval that is
	// far more than one day holds, but the aggregation only counts.
	ctx := context.Background()
	now := h.mod.now().UTC().Truncate(24 * time.Hour)
	for i, down := range []int64{100, 25, 0} {
		day := now.AddDate(0, 0, -3+i)
		ok := int(100 - down)
		for j := range 100 {
			_, err := h.pool.Exec(ctx, `
				INSERT INTO monitor_results (monitor_id, ts, ok, latency_ms, error)
				VALUES ($1, $2, $3, 10, '')`,
				mon.ID, day.Add(time.Duration(j)*time.Second), j < ok)
			if err != nil {
				t.Fatal(err)
			}
		}
	}

	res := h.admin.Do(http.MethodGet, "/api/v1/monitors/"+mon.ID+"/uptime?days=7", nil).Expect(t, http.StatusOK)
	var got MonitorUptime
	res.JSON(t, &got)
	if len(got.Days) != 7 {
		t.Fatalf("got %d days, want 7 (dense)", len(got.Days))
	}
	// Anchor by date, not by position: the window always ends on the running
	// UTC day, which has no seeded results.
	byDate := make(map[string]UptimeDay, len(got.Days))
	for _, d := range got.Days {
		byDate[d.Date] = d
	}
	wantPct := []float64{0, 75, 100}
	for i, want := range wantPct {
		day, ok := byDate[now.AddDate(0, 0, -3+i).Format("2006-01-02")]
		if !ok {
			t.Fatalf("day %d missing from the response", i)
		}
		if day.UptimePct == nil || *day.UptimePct != want || day.Checks != 100 || day.Down != 100-int64(want) {
			t.Fatalf("day %d = %+v, want %v%%", i, day, want)
		}
	}
	today := now.Format("2006-01-02")
	if first := byDate[today]; first.UptimePct != nil || first.Checks != 0 {
		t.Fatalf("today = %+v, want an empty day", first)
	}
	wantOverall := 100.0 * 175 / 300
	if got.UptimePct == nil || *got.UptimePct != wantOverall {
		t.Fatalf("overall = %v, want %v", got.UptimePct, wantOverall)
	}

	// days is clamped, no monitor → 404.
	h.admin.Do(http.MethodGet, "/api/v1/monitors/"+mon.ID+"/uptime?days=9999", nil).Expect(t, http.StatusOK)
	h.admin.Do(http.MethodGet, "/api/v1/monitors/00000000-0000-0000-0000-000000000000/uptime", nil).Expect(t, http.StatusNotFound)
}
