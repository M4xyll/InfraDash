package telemetry

import (
	"net/http"
	"testing"
	"time"
)

// Regression for the 7d/30d bandwidth history: statistics and chart must
// cover the whole range, not only the last 60 hours (720 x 5-minute buckets).
func TestBandwidthHistoryLongRanges(t *testing.T) {
	h := newHarness(t)
	srv := h.insertAsset("server", "srv-long", "agent", nil)
	now := time.Now().UTC()
	h.mod.now = func() time.Time { return now }
	end := alignDown(now, rollupStep)
	start := end.Add(-6 * 24 * time.Hour)
	old := end.Add(-29 * 24 * time.Hour)

	// 6 days of rollups at 1 Mbit/s, the last 60 hours at 100 Mbit/s, plus
	// one bucket 29 days ago (only inside the 30d range).
	h.exec(`INSERT INTO metric_rollups (asset_id, bucket, samples, net_rx_bps_avg, net_rx_bps_max, net_tx_bps_avg, net_tx_bps_max)
	        SELECT $1, b, 30, CASE WHEN b >= $4 THEN 100000000 ELSE 1000000 END, 100000000, 1000, 1000
	          FROM generate_series($2::timestamptz, $3::timestamptz, interval '5 minutes') b`,
		srv, start, end.Add(-rollupStep), end.Add(-60*time.Hour))
	h.exec(`INSERT INTO metric_rollups (asset_id, bucket, samples, net_rx_bps_avg, net_rx_bps_max, net_tx_bps_avg, net_tx_bps_max)
	        VALUES ($1, $2, 30, 1000000, 1000000, 1000, 1000)`, srv, old)

	const lowBuckets, highBuckets = 84 * 12, 60 * 12 // 84 h at 1 Mbit/s, 60 h at 100 Mbit/s
	cases := []struct {
		rng        string
		step       int64
		low        int // 1 Mbit/s buckets in range
		firstPoint time.Time
	}{
		{"7d", 900, lowBuckets, alignDown(start, 15*time.Minute)},
		{"30d", 3600, lowBuckets + 1, alignDown(old, time.Hour)},
	}
	for _, c := range cases {
		n := float64(c.low + highBuckets)
		wantAvg := int64((float64(c.low)*1e6 + highBuckets*1e8) / n)
		wantBytes := int64((float64(c.low)*1e6 + highBuckets*1e8) * rollupStep.Seconds() / 8)
		for _, q := range []string{"range=" + c.rng, "range=" + c.rng + "&asset_id=" + srv} {
			var hist BandwidthHistory
			h.admin.Do(http.MethodGet, "/api/v1/bandwidth/history?"+q, nil).Expect(t, http.StatusOK).JSON(t, &hist)
			if hist.StepSeconds != c.step || len(hist.Points) == 0 || len(hist.Points) > maxPoints {
				t.Fatalf("%s: step %d, %d points", q, hist.StepSeconds, len(hist.Points))
			}
			first, last := hist.Points[0].TS, hist.Points[len(hist.Points)-1].TS
			if !first.Equal(c.firstPoint) || last.Before(end.Add(-time.Hour)) {
				t.Errorf("%s: chart spans %s .. %s, want from %s", q, first, last, c.firstPoint)
			}
			st := hist.Stats
			if d := st.RxAvg - wantAvg; d < -1 || d > 1 {
				t.Errorf("%s: rx avg %d, want %d", q, st.RxAvg, wantAvg)
			}
			if st.RxP95 != 100_000_000 || st.RxMax != 100_000_000 || st.TxAvg != 1000 {
				t.Errorf("%s: stats %+v", q, st)
			}
			if d := st.RxBytes - wantBytes; d < -1000 || d > 1000 {
				t.Errorf("%s: rx bytes %d, want %d", q, st.RxBytes, wantBytes)
			}
		}
	}
}
