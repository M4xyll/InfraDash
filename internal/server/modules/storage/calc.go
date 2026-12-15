package storage

import "math"

// freeBytes is total - used, never negative: discovered pools can briefly
// report used > total (thin provisioning, racy counters) and a negative free
// space would be meaningless in the UI.
func freeBytes(total, used int64) int64 {
	if used >= total {
		return 0
	}
	return total - used
}

// percentOf returns part / total * 100 rounded to two decimals, 0 when total
// is not positive. It is deliberately not capped at 100: overcommit and
// over-full thin pools legitimately exceed it.
func percentOf(part, total int64) float64 {
	if total <= 0 || part <= 0 {
		return 0
	}
	return round2(float64(part) / float64(total) * 100)
}

// round2 rounds to two decimals (stable JSON output, no 33.33333333333).
func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// capacity holds the computed capacity fields shared by pools, targets and
// the summary.
type capacity struct {
	Free     int64
	UsagePct float64
}

// computeCapacity derives free bytes and usage percentage.
func computeCapacity(total, used int64) capacity {
	return capacity{Free: freeBytes(total, used), UsagePct: percentOf(used, total)}
}
