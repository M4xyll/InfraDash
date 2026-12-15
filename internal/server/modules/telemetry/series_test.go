package telemetry

import (
	"math"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/internal/server/httpx"
)

func TestStepFor(t *testing.T) {
	want := map[string]time.Duration{
		"1h":  10 * time.Second,
		"6h":  30 * time.Second,
		"24h": 5 * time.Minute,
		"7d":  15 * time.Minute,
		"30d": time.Hour,
	}
	for key, rng := range httpx.TimeRanges {
		step := stepFor(rng)
		if step != want[key] {
			t.Errorf("%s: step %v, want %v", key, step, want[key])
		}
		if n := rng / step; n > maxPoints {
			t.Errorf("%s: %d buckets exceed %d", key, n, maxPoints)
		}
		base := rawBaseStep
		if usesRollups(rng) {
			base = rollupStep
		}
		if step%base != 0 {
			t.Errorf("%s: step %v is not a multiple of %v", key, step, base)
		}
		// date_bin buckets are only stable across days when the step divides a day.
		if (24*time.Hour)%step != 0 {
			t.Errorf("%s: step %v does not divide a day", key, step)
		}
	}
	if usesRollups(time.Hour) || usesRollups(6*time.Hour) || !usesRollups(24*time.Hour) {
		t.Fatal("raw/rollup split")
	}
}

func TestAlignDown(t *testing.T) {
	ts := time.Date(2026, 12, 15, 10, 7, 42, 500, time.UTC)
	if got := alignDown(ts, 5*time.Minute); !got.Equal(time.Date(2026, 12, 15, 10, 5, 0, 0, time.UTC)) {
		t.Fatalf("5m: %v", got)
	}
	if got := alignDown(ts, 15*time.Minute); !got.Equal(time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("15m: %v", got)
	}
	if got := alignDown(ts, 10*time.Second); !got.Equal(time.Date(2026, 12, 15, 10, 7, 40, 0, time.UTC)) {
		t.Fatalf("10s: %v", got)
	}
	// Non-UTC input is normalised.
	paris := time.FixedZone("CET", 3600)
	if got := alignDown(ts.In(paris), time.Hour); got.Location() != time.UTC || got.Hour() != 10 {
		t.Fatalf("zone: %v", got)
	}
}

func TestSeriesWindow(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 7, 42, 0, time.UTC)
	for key, rng := range httpx.TimeRanges {
		step := stepFor(rng)
		from := seriesWindow(now, rng, step)
		if !alignDown(from, step).Equal(from) {
			t.Errorf("%s: window start %v not aligned", key, from)
		}
		if now.Sub(from) > rng {
			t.Errorf("%s: window %v longer than the range", key, now.Sub(from))
		}
		// Buckets from `from` up to the one containing now.
		buckets := int(alignDown(now, step).Sub(from)/step) + 1
		if buckets > maxPoints || buckets < 1 {
			t.Errorf("%s: %d buckets", key, buckets)
		}
	}
	// Exactly aligned "now" still yields at most maxPoints buckets.
	aligned := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	from := seriesWindow(aligned, 30*24*time.Hour, time.Hour)
	if n := int(aligned.Sub(from)/time.Hour) + 1; n != maxPoints {
		t.Fatalf("30d aligned: %d buckets", n)
	}
}

// Regression: the 5-minute statistics buckets of 7d/30d used to be capped to
// maxPoints (60 h), so p95/avg/volumes ignored most of the range.
func TestStatsWindowCoversTheRange(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 7, 42, 0, time.UTC)
	for key, rng := range httpx.TimeRanges {
		step := stepFor(rng)
		from := statsWindow(now, rng, step)
		if !alignDown(from, rollupStep).Equal(from) {
			t.Errorf("%s: stats window start %v not on a 5-minute boundary", key, from)
		}
		if span := now.Sub(from); span > rng || span < rng-step-rollupStep {
			t.Errorf("%s: stats window %v does not cover the range", key, span)
		}
		if usesRollups(rng) && !from.Equal(seriesWindow(now, rng, step)) {
			t.Errorf("%s: stats window %v differs from the chart window", key, from)
		}
	}
	// 30 days of 5-minute buckets: far more than maxPoints, never capped.
	if n := int(now.Sub(statsWindow(now, 30*24*time.Hour, time.Hour)) / rollupStep); n < 8600 {
		t.Fatalf("30d stats window holds %d buckets", n)
	}
}

func TestPercentileContMatchesPostgres(t *testing.T) {
	// SELECT percentile_cont(0.95) WITHIN GROUP (ORDER BY v) FROM generate_series(1,10) v; → 9.55
	vals := []float64{7, 3, 1, 10, 2, 9, 4, 8, 6, 5}
	if got := percentileCont(vals, 0.95); math.Abs(got-9.55) > 1e-9 {
		t.Fatalf("p95 = %v, want 9.55", got)
	}
	if vals[0] != 7 {
		t.Fatal("input mutated")
	}
	if got := percentileCont([]float64{42}, 0.95); got != 42 {
		t.Fatalf("single value: %v", got)
	}
	if got := percentileCont(nil, 0.95); got != 0 {
		t.Fatalf("empty: %v", got)
	}
	if got := percentileCont([]float64{0, 100}, 0.5); got != 50 {
		t.Fatalf("median: %v", got)
	}
}

func TestBandwidthStats(t *testing.T) {
	t0 := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	buckets := []bwBucket{
		{TS: t0, Rx: 8_000, Tx: 800},
		{TS: t0.Add(5 * time.Minute), Rx: 16_000, Tx: 1600},
		{TS: t0.Add(10 * time.Minute), Rx: 8_000, Tx: 800}, // current bucket, 1 minute elapsed
	}
	now := t0.Add(11 * time.Minute)
	points := []BandwidthPoint{{TS: t0, RxBps: 20_000, TxBps: 100}}
	st := bandwidthStats(buckets, points, now)

	if st.RxAvg != 10_667 || st.TxAvg != 1_067 {
		t.Errorf("avg %d/%d", st.RxAvg, st.TxAvg)
	}
	if st.RxMax != 20_000 { // a visible point peak wins over bucket averages
		t.Errorf("rx max %d", st.RxMax)
	}
	if st.TxMax != 1600 {
		t.Errorf("tx max %d", st.TxMax)
	}
	// p95 of {8000, 8000, 16000}: pos 1.9 → 8000 + 0.9*8000.
	if st.RxP95 != 15_200 {
		t.Errorf("rx p95 %d", st.RxP95)
	}
	// bits: 8000*300 + 16000*300 + 8000*60 = 7_680_000 → 960_000 bytes.
	if st.RxBytes != 960_000 {
		t.Errorf("rx bytes %d", st.RxBytes)
	}
	if st.TxBytes != 96_000 {
		t.Errorf("tx bytes %d", st.TxBytes)
	}
	if empty := bandwidthStats(nil, nil, now); empty != (BandwidthStats{}) {
		t.Errorf("empty stats %+v", empty)
	}
}

func TestRebin(t *testing.T) {
	t0 := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	var buckets []bwBucket
	for i := range 6 { // 10:00 .. 10:25
		buckets = append(buckets, bwBucket{TS: t0.Add(time.Duration(i) * 5 * time.Minute), Rx: float64(i * 100), Tx: 1})
	}
	got := rebin(buckets, 15*time.Minute)
	if len(got) != 2 {
		t.Fatalf("points %+v", got)
	}
	if !got[0].TS.Equal(t0) || got[0].RxBps != 100 || !got[1].TS.Equal(t0.Add(15*time.Minute)) || got[1].RxBps != 400 {
		t.Fatalf("points %+v", got)
	}
	if out := rebin(nil, time.Hour); out == nil || len(out) != 0 {
		t.Fatal("empty rebin must be an empty, non-nil list")
	}
}

func TestUsageAndTotal(t *testing.T) {
	if pct, ok := usagePct(500_000_000, 100, 1000); !ok || pct != 50 {
		t.Fatalf("usage %v %v", pct, ok)
	}
	if _, ok := usagePct(1, 1, 0); ok {
		t.Fatal("unknown capacity must not yield a percentage")
	}
	if pct, _ := usagePct(1, 333_333, 1); pct != 33.33 {
		t.Fatalf("rounding %v", pct)
	}

	cap1, cap2 := int64(1000), int64(500)
	servers := []serverCapacity{{ID: "a", CapacityMbps: &cap1}, {ID: "b", CapacityMbps: &cap2}, {ID: "c"}}
	rx, tx := int64(300_000_000), int64(150_000_000)
	live := func(id string) (lm events.LiveMetrics, ok bool) {
		if id == "a" || id == "c" {
			lm.NetRxBps, lm.NetTxBps = &rx, &tx
			return lm, true
		}
		return lm, false
	}
	tot := computeTotal(servers, live, 0)
	if tot.RxBps != 600_000_000 || tot.TxBps != 300_000_000 || tot.CapacityMbps != 1500 || tot.UsagePct != 40 {
		t.Fatalf("total %+v", tot)
	}
	if tot := computeTotal(servers, live, 10_000); tot.CapacityMbps != 10_000 || tot.UsagePct != 6 {
		t.Fatalf("configured capacity %+v", tot)
	}
	if tot := computeTotal(nil, live, 0); tot.UsagePct != 0 || tot.CapacityMbps != 0 {
		t.Fatalf("no servers %+v", tot)
	}
}

func TestRollupWindow(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 7, 10, 0, time.UTC)
	from, to := rollupWindow(now, false, 48*time.Hour)
	if !to.Equal(time.Date(2026, 12, 15, 10, 5, 0, 0, time.UTC)) || to.Sub(from) != rollupLookback {
		t.Fatalf("steady window %v - %v", from, to)
	}
	// Within the grace period the bucket that just closed is not processed yet.
	_, to = rollupWindow(time.Date(2026, 12, 15, 10, 5, 10, 0, time.UTC), false, 48*time.Hour)
	if !to.Equal(time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("grace: to %v", to)
	}
	from, to = rollupWindow(now, true, 6*time.Hour)
	if to.Sub(from) > 6*time.Hour-rawRetentionSafetyRange || to.Sub(from) < 5*time.Hour {
		t.Fatalf("backfill bounded by retention: %v", to.Sub(from))
	}
	from, to = rollupWindow(now, true, 720*time.Hour)
	if to.Sub(from) != rollupBackfill {
		t.Fatalf("backfill %v", to.Sub(from))
	}
}
