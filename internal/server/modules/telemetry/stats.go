package telemetry

import (
	"math"
	"slices"
	"time"
)

// bwBucket is a 5-minute bandwidth bucket: average rates in bits/s over the
// bucket (summed over servers for the total series).
type bwBucket struct {
	TS time.Time
	Rx float64
	Tx float64
}

// percentileCont mirrors PostgreSQL percentile_cont: linear interpolation
// between the two closest ranks of the sorted values. p is in [0, 1].
func percentileCont(values []float64, p float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	pos := p * float64(len(sorted)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	if lo == hi {
		return sorted[lo]
	}
	return sorted[lo] + (pos-float64(lo))*(sorted[hi]-sorted[lo])
}

// bandwidthStats computes the history statistics. Averages and the 95th
// percentile are taken over 5-minute bucket averages (the usual "burstable
// billing" definition); the maximum also considers the returned points so it
// is never below a peak visible on the chart. Volumes integrate each bucket
// average over the time it covers (the current bucket only up to now).
func bandwidthStats(buckets []bwBucket, points []BandwidthPoint, now time.Time) BandwidthStats {
	var st BandwidthStats
	if len(buckets) == 0 && len(points) == 0 {
		return st
	}
	rx := make([]float64, 0, len(buckets))
	tx := make([]float64, 0, len(buckets))
	var rxSum, txSum, rxMax, txMax, rxBits, txBits float64
	for _, b := range buckets {
		rx, tx = append(rx, b.Rx), append(tx, b.Tx)
		rxSum, txSum = rxSum+b.Rx, txSum+b.Tx
		rxMax, txMax = math.Max(rxMax, b.Rx), math.Max(txMax, b.Tx)
		covered := min(rollupStep, now.Sub(b.TS))
		if covered > 0 {
			rxBits += b.Rx * covered.Seconds()
			txBits += b.Tx * covered.Seconds()
		}
	}
	for _, p := range points {
		rxMax, txMax = math.Max(rxMax, float64(p.RxBps)), math.Max(txMax, float64(p.TxBps))
	}
	if n := float64(len(buckets)); n > 0 {
		st.RxAvg, st.TxAvg = roundI64(rxSum/n), roundI64(txSum/n)
	}
	st.RxMax, st.TxMax = roundI64(rxMax), roundI64(txMax)
	st.RxP95, st.TxP95 = roundI64(percentileCont(rx, 0.95)), roundI64(percentileCont(tx, 0.95))
	st.RxBytes, st.TxBytes = roundI64(rxBits/8), roundI64(txBits/8)
	return st
}

// rebin averages 5-minute buckets (sorted by time) into buckets of width
// step aligned on seriesOrigin.
func rebin(buckets []bwBucket, step time.Duration) []BandwidthPoint {
	out := []BandwidthPoint{}
	var cur time.Time
	var rxSum, txSum float64
	var n int
	flush := func() {
		if n > 0 {
			out = append(out, BandwidthPoint{TS: cur, RxBps: roundI64(rxSum / float64(n)), TxBps: roundI64(txSum / float64(n))})
		}
	}
	for _, b := range buckets {
		ts := alignDown(b.TS, step)
		if n > 0 && !ts.Equal(cur) {
			flush()
			rxSum, txSum, n = 0, 0, 0
		}
		cur = ts
		rxSum, txSum, n = rxSum+b.Rx, txSum+b.Tx, n+1
	}
	flush()
	return out
}

// roundI64 rounds to the nearest integer, saturating at the int64 bounds.
func roundI64(f float64) int64 {
	switch {
	case math.IsNaN(f):
		return 0
	case f >= math.MaxInt64:
		return math.MaxInt64
	case f <= math.MinInt64:
		return math.MinInt64
	}
	return int64(math.Round(f))
}
