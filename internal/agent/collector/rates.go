package collector

import (
	"math"
	"time"
)

// CounterRate converts the delta of a cumulative byte counter between two
// samples into bits per second (InfraDash "*_bps" convention). A decreasing
// counter (reset, 32-bit wrap, interface or container re-created) or a
// non-positive interval yields 0 for that tick: a wrong spike is worse than a
// one-tick gap on a real-time dashboard.
func CounterRate(prev, cur uint64, elapsed time.Duration) uint64 {
	if cur < prev || elapsed <= 0 {
		return 0
	}
	bps := math.Round(float64(cur-prev) * 8 / elapsed.Seconds())
	if math.IsNaN(bps) || bps < 0 {
		return 0
	}
	if bps >= math.MaxUint64 {
		return math.MaxUint64
	}
	return uint64(bps)
}

// counterPair is a pair of cumulative byte counters (rx/tx or read/write).
type counterPair struct {
	a, b uint64
}

// pairRates applies CounterRate to both counters.
func pairRates(prev, cur counterPair, elapsed time.Duration) (uint64, uint64) {
	return CounterRate(prev.a, cur.a, elapsed), CounterRate(prev.b, cur.b, elapsed)
}

// saturatingAdd adds without overflowing.
func saturatingAdd(a, b uint64) uint64 {
	if a > math.MaxUint64-b {
		return math.MaxUint64
	}
	return a + b
}

// clampPercent bounds a percentage to [0, max], mapping NaN/Inf to 0.
func clampPercent(v, max float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	if v > max {
		return max
	}
	return math.Round(v*100) / 100
}
