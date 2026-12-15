package telemetry

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/internal/server/settings"
)

// seedSamples inserts one sample every 10 s over the 30 minutes before the
// harness seed time (shared by every asset so their buckets line up).
func (h *harness) seedSamples(assetID string, rx, tx int64) {
	h.t.Helper()
	if h.seedAt.IsZero() {
		h.seedAt = time.Now().UTC().Truncate(time.Second)
	}
	h.exec(`
		INSERT INTO metric_samples (asset_id, ts, cpu_pct, mem_used, mem_total, disk_used, disk_total, load1, net_rx_bps, net_tx_bps)
		SELECT $1, g, 10, 100, 1000, 50, 500, 1.5, $2, $3
		  FROM generate_series($4::timestamptz - interval '30 minutes', $4::timestamptz, interval '10 seconds') g`,
		assetID, rx, tx, h.seedAt)
}

func TestAssetSeries(t *testing.T) {
	h := newHarness(t)
	asset := h.insertAsset("server", "metrics", "agent", nil)
	h.seedSamples(asset, 8000, 800)

	res := h.admin.Do(http.MethodGet, "/api/v1/metrics/assets/"+asset+"?range=1h", nil).Expect(t, http.StatusOK)
	var raw struct {
		Points []json.RawMessage `json:"points"`
	}
	res.JSON(t, &raw)
	var top json.RawMessage
	res.JSON(t, &top)
	assertExactKeys(t, "MetricSeries", top, "asset_id", "range", "step_seconds", "points")
	assertExactKeys(t, "MetricPoint", raw.Points[0], "ts", "cpu_pct", "mem_used", "mem_total", "disk_used", "disk_total",
		"net_rx_bps", "net_tx_bps", "load1")
	var s MetricSeries
	res.JSON(t, &s)
	if s.AssetID != asset || s.Range != "1h" || s.StepSeconds != 10 || len(s.Points) != 181 {
		t.Fatalf("1h series: step %d, %d points", s.StepSeconds, len(s.Points))
	}
	p := s.Points[len(s.Points)-1]
	if *p.CPUPct != 10 || *p.MemUsed != 100 || *p.NetRxBps != 8000 || *p.Load1 != 1.5 || p.TS.Location() != time.UTC {
		t.Fatalf("point %+v", p)
	}
	for i := 1; i < len(s.Points); i++ {
		if !s.Points[i].TS.After(s.Points[i-1].TS) {
			t.Fatal("points not ordered")
		}
	}

	h.admin.Do(http.MethodGet, "/api/v1/metrics/assets/"+asset+"?range=6h", nil).Expect(t, http.StatusOK).JSON(t, &s)
	if s.StepSeconds != 30 || len(s.Points) < 60 || len(s.Points) > 62 || *s.Points[0].NetRxBps != 8000 {
		t.Fatalf("6h series: step %d, %d points", s.StepSeconds, len(s.Points))
	}

	// 24h is served from rollups; before the job ran the raw tail covers it.
	h.admin.Do(http.MethodGet, "/api/v1/metrics/assets/"+asset+"?range=24h", nil).Expect(t, http.StatusOK).JSON(t, &s)
	tailOnly := len(s.Points)
	if s.StepSeconds != 300 || tailOnly < 7 || tailOnly > 8 || s.Points[0].Load1 != nil || *s.Points[0].CPUPct != 10 {
		t.Fatalf("24h (tail only): step %d, %d points %+v", s.StepSeconds, tailOnly, s.Points[0])
	}
	now := time.Now().UTC()
	if _, err := h.mod.rollupRange(context.Background(), alignDown(now.Add(-time.Hour), rollupStep), alignDown(now, rollupStep)); err != nil {
		t.Fatal(err)
	}
	h.admin.Do(http.MethodGet, "/api/v1/metrics/assets/"+asset+"?range=24h", nil).Expect(t, http.StatusOK).JSON(t, &s)
	if len(s.Points) != tailOnly || *s.Points[len(s.Points)-1].NetRxBps != 8000 || *s.Points[0].MemUsed != 100 {
		t.Fatalf("24h (rollups + tail): %d points, want %d", len(s.Points), tailOnly)
	}
	h.admin.Do(http.MethodGet, "/api/v1/metrics/assets/"+asset+"?range=30d", nil).Expect(t, http.StatusOK).JSON(t, &s)
	if s.StepSeconds != 3600 || len(s.Points) < 1 || len(s.Points) > 2 || *s.Points[0].CPUPct != 10 {
		t.Fatalf("30d: step %d, %d points", s.StepSeconds, len(s.Points))
	}

	h.admin.Do(http.MethodGet, "/api/v1/metrics/assets/"+asset+"?range=2h", nil).Expect(t, http.StatusUnprocessableEntity)
	h.admin.Do(http.MethodGet, "/api/v1/metrics/assets/00000000-0000-4000-8000-000000000000", nil).Expect(t, http.StatusNotFound)
	empty := h.insertAsset("server", "empty", "manual", nil)
	var raw2 map[string]json.RawMessage
	h.admin.Do(http.MethodGet, "/api/v1/metrics/assets/"+empty, nil).Expect(t, http.StatusOK).JSON(t, &raw2)
	if string(raw2["points"]) != "[]" {
		t.Fatalf("empty points %s", raw2["points"])
	}
}

// rollupDump returns the rollups as text, for idempotency comparisons.
func (h *harness) rollupDump() string {
	h.t.Helper()
	var dump string
	h.scalar(&dump, `SELECT COALESCE(string_agg(r::text, '|' ORDER BY asset_id, bucket), '') FROM metric_rollups r`)
	return dump
}

func TestRollupsIdempotentAndRetention(t *testing.T) {
	h := newHarness(t)
	asset := h.insertAsset("server", "r", "agent", nil)
	h.seedSamples(asset, 6000, 600)
	ctx := context.Background()
	now := time.Now().UTC()
	from, to := alignDown(now.Add(-time.Hour), rollupStep), alignDown(now, rollupStep)

	if _, err := h.mod.rollupRange(ctx, from, to); err != nil {
		t.Fatal(err)
	}
	first := h.rollupDump()
	var buckets, samples int
	var avg int64
	h.scalar(&buckets, `SELECT count(*) FROM metric_rollups WHERE asset_id = $1`, asset)
	h.scalar(&samples, `SELECT max(samples) FROM metric_rollups WHERE asset_id = $1`, asset)
	h.scalar(&avg, `SELECT max(net_rx_bps_avg) FROM metric_rollups WHERE asset_id = $1`, asset)
	if buckets < 6 || buckets > 7 || samples != 30 || avg != 6000 {
		t.Fatalf("rollups: %d buckets, %d samples, avg %d", buckets, samples, avg)
	}
	var open int
	h.scalar(&open, `SELECT count(*) FROM metric_rollups WHERE bucket >= $1`, to)
	if open != 0 {
		t.Fatal("the current (open) bucket was rolled up")
	}

	// Re-running over the same window changes nothing...
	if _, err := h.mod.rollupRange(ctx, from, to); err != nil {
		t.Fatal(err)
	}
	if again := h.rollupDump(); again != first {
		t.Fatalf("rollup not idempotent:\n%s\n%s", first, again)
	}
	// ...the job's own windows (backfill then lookback) neither...
	job := &rollupJob{m: h.mod}
	for range 2 {
		if err := job.run(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if again := h.rollupDump(); again != first {
		t.Fatal("rollup job changed already rolled-up buckets")
	}
	// ...while late corrections of raw data are picked up (upsert).
	h.exec(`UPDATE metric_samples SET net_rx_bps = 12000 WHERE asset_id = $1 AND ts >= $2 AND ts < $3`,
		asset, to.Add(-rollupStep), to)
	if _, err := h.mod.rollupRange(ctx, from, to); err != nil {
		t.Fatal(err)
	}
	h.scalar(&avg, `SELECT net_rx_bps_avg FROM metric_rollups WHERE asset_id = $1 AND bucket = $2`, asset, to.Add(-rollupStep))
	if avg != 12000 {
		t.Fatalf("updated bucket avg %d", avg)
	}

	// Retention deletes old raw samples and rollups only.
	h.exec(`INSERT INTO metric_samples (asset_id, ts, cpu_pct) SELECT $1, now() - interval '100 hours' - g * interval '1 second', 1
		FROM generate_series(1, 12000) g`, asset)
	h.exec(`INSERT INTO metric_rollups (asset_id, bucket, samples) VALUES ($1, date_bin('5 minutes', now() - interval '100 days', TIMESTAMPTZ '2000-01-01'), 1)`, asset)
	if err := h.mod.applyRetention(ctx); err != nil {
		t.Fatal(err)
	}
	var oldSamples, recentSamples, oldRollups, recentRollups int
	h.scalar(&oldSamples, `SELECT count(*) FROM metric_samples WHERE ts < now() - interval '48 hours'`)
	h.scalar(&recentSamples, `SELECT count(*) FROM metric_samples WHERE ts >= now() - interval '48 hours'`)
	h.scalar(&oldRollups, `SELECT count(*) FROM metric_rollups WHERE bucket < now() - interval '90 days'`)
	h.scalar(&recentRollups, `SELECT count(*) FROM metric_rollups`)
	if oldSamples != 0 || recentSamples != 181 || oldRollups != 0 || recentRollups != buckets {
		t.Fatalf("retention: old=%d recent=%d oldRollups=%d rollups=%d", oldSamples, recentSamples, oldRollups, recentRollups)
	}
}

func TestBandwidth(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	a := h.insertAsset("server", "alpha", "agent", nil)
	b := h.insertAsset("server", "bravo", "agent", nil)
	vm := h.insertAsset("vm", "guest", "proxmox", &a)
	h.insertAsset("server", "idle", "manual", nil) // no live data: not listed
	h.exec(`UPDATE assets SET bandwidth_capacity_mbps = 1000 WHERE id = $1`, a)
	h.seedSamples(a, 8000, 800)
	h.seedSamples(b, 2000, 200)
	h.seedSamples(vm, 5000, 500)

	now := time.Now().UTC()
	rates := func(rx, tx int64) events.LiveMetrics {
		return events.LiveMetrics{TS: now, NetRxBps: &rx, NetTxBps: &tx}
	}
	for id, lm := range map[string]events.LiveMetrics{a: rates(300e6, 100e6), b: rates(100e6, 300e6), vm: rates(50e6, 1e6)} {
		lm.AssetID = id
		h.mod.live.Set(lm)
	}

	res := h.admin.Do(http.MethodGet, "/api/v1/bandwidth/summary", nil).Expect(t, http.StatusOK)
	var raw struct {
		Total  json.RawMessage   `json:"total"`
		Assets []json.RawMessage `json:"assets"`
	}
	res.JSON(t, &raw)
	var top json.RawMessage
	res.JSON(t, &top)
	assertExactKeys(t, "BandwidthSummary", top, "ts", "total", "assets")
	assertExactKeys(t, "BandwidthSummary.total", raw.Total, "rx_bps", "tx_bps", "capacity_mbps", "usage_pct")
	assertExactKeys(t, "BandwidthAsset", raw.Assets[0], "asset", "parent_id", "location_id", "rx_bps", "tx_bps",
		"capacity_mbps", "usage_pct")
	var sum BandwidthSummary
	res.JSON(t, &sum)
	if sum.Total.RxBps != 400e6 || sum.Total.TxBps != 400e6 || sum.Total.CapacityMbps != 1000 || sum.Total.UsagePct != 40 {
		t.Fatalf("total %+v", sum.Total)
	}
	if len(sum.Assets) != 3 || sum.Assets[0].Asset.ID != a || sum.Assets[1].Asset.ID != b || sum.Assets[2].Asset.ID != vm {
		t.Fatalf("assets %+v", sum.Assets)
	}
	if *sum.Assets[0].UsagePct != 30 || sum.Assets[1].UsagePct != nil || sum.Assets[1].CapacityMbps != nil ||
		*sum.Assets[2].ParentID != a {
		t.Fatalf("asset rows %+v", sum.Assets)
	}

	if err := h.mod.settings.Set(ctx, settings.BandwidthTotalCapacity, 2000); err != nil {
		t.Fatal(err)
	}
	sub := h.subscribe(events.BandwidthTotal)
	if err := h.mod.publishBandwidthTotal(ctx); err != nil {
		t.Fatal(err)
	}
	evs := drain(sub)
	if len(evs) != 1 {
		t.Fatalf("events %v", evs)
	}
	if d := evs[0].Data.(events.BandwidthTotalData); d.RxBps != 400e6 || d.CapacityMbps != 2000 || d.UsagePct != 20 {
		t.Fatalf("bandwidth.total %+v", d)
	}

	// History of one asset (raw resolution).
	res = h.admin.Do(http.MethodGet, "/api/v1/bandwidth/history?asset_id="+a+"&range=1h", nil).Expect(t, http.StatusOK)
	res.JSON(t, &top)
	assertExactKeys(t, "BandwidthHistory", top, "asset_id", "range", "step_seconds", "points", "stats")
	var hist BandwidthHistory
	res.JSON(t, &hist)
	if hist.AssetID == nil || *hist.AssetID != a || hist.StepSeconds != 10 || len(hist.Points) != 181 ||
		hist.Points[0].RxBps != 8000 || hist.Stats.RxAvg != 8000 || hist.Stats.RxP95 != 8000 || hist.Stats.RxMax != 8000 {
		t.Fatalf("asset history %+v (%d points)", hist.Stats, len(hist.Points))
	}
	// ~30 minutes at 1000 B/s (8000 bit/s); the first 5-minute bucket counts in full.
	if hist.Stats.RxBytes < 1_700_000 || hist.Stats.RxBytes > 2_200_000 {
		t.Fatalf("rx bytes %d", hist.Stats.RxBytes)
	}

	// Total history: servers only (the VM is not double counted).
	var total BandwidthHistory
	h.admin.Do(http.MethodGet, "/api/v1/bandwidth/history?range=6h", nil).Expect(t, http.StatusOK).JSON(t, &total)
	if total.AssetID != nil || total.StepSeconds != 30 || total.Stats.RxAvg != 10_000 || total.Points[0].RxBps != 10_000 ||
		total.Stats.TxMax != 1000 {
		t.Fatalf("total history %+v first %+v", total.Stats, total.Points[0])
	}
	var nullID map[string]json.RawMessage
	h.admin.Do(http.MethodGet, "/api/v1/bandwidth/history", nil).Expect(t, http.StatusOK).JSON(t, &nullID)
	if string(nullID["asset_id"]) != "null" || string(nullID["range"]) != `"24h"` {
		t.Fatalf("defaults %s %s", nullID["asset_id"], nullID["range"])
	}
	// Rollup ranges are re-binned from 5-minute buckets.
	h.admin.Do(http.MethodGet, "/api/v1/bandwidth/history?range=7d", nil).Expect(t, http.StatusOK).JSON(t, &total)
	if total.StepSeconds != 900 || len(total.Points) < 2 || len(total.Points) > 4 || total.Points[0].RxBps != 10_000 ||
		total.Stats.RxP95 != 10_000 {
		t.Fatalf("7d history %+v %+v", total.Stats, total.Points)
	}

	h.admin.Do(http.MethodGet, "/api/v1/bandwidth/history?asset_id=00000000-0000-4000-8000-000000000000", nil).
		Expect(t, http.StatusNotFound)
	h.admin.Do(http.MethodGet, "/api/v1/bandwidth/history?asset_id=nope", nil).Expect(t, http.StatusUnprocessableEntity)

	// Live metrics: every fresh sample, sorted by asset id.
	var live struct {
		Items []json.RawMessage `json:"items"`
	}
	h.admin.Do(http.MethodGet, "/api/v1/metrics/live", nil).Expect(t, http.StatusOK).JSON(t, &live)
	if len(live.Items) != 3 {
		t.Fatalf("live items %d", len(live.Items))
	}
	assertExactKeys(t, "LiveMetrics", live.Items[0], "asset_id", "ts", "cpu_pct", "mem_used", "mem_total", "disk_used",
		"disk_total", "net_rx_bps", "net_tx_bps", "load1")
}
