package telemetry

import "time"

// Metric series bucketing. Every series is binned with date_bin on a fixed
// origin so buckets are stable across requests (charts do not "wobble"), and
// the window is chosen so a series never exceeds maxPoints buckets.
const (
	maxPoints = 720
	// rawBaseStep is the finest step of raw series (the default report
	// interval: finer buckets would mostly be empty).
	rawBaseStep = 10 * time.Second
	// rollupStep is the width of metric_rollups buckets.
	rollupStep = 5 * time.Minute
	// rawMaxRange is the longest range served from raw samples (the minimum
	// raw retention is 6 h); longer ranges use rollups.
	rawMaxRange = 6 * time.Hour
)

// seriesOrigin is the date_bin origin shared by Go and SQL (seriesOriginSQL).
var seriesOrigin = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

const seriesOriginSQL = `TIMESTAMPTZ '2000-01-01 00:00:00+00'`

// usesRollups reports whether a range is served from 5-minute rollups.
func usesRollups(rng time.Duration) bool { return rng > rawMaxRange }

// stepFor returns the bucket width of a range: the smallest multiple of the
// base resolution that keeps the series within maxPoints buckets.
func stepFor(rng time.Duration) time.Duration {
	base := rawBaseStep
	if usesRollups(rng) {
		base = rollupStep
	}
	minStep := (rng + maxPoints - 1) / maxPoints // ceil(rng / maxPoints)
	n := (minStep + base - 1) / base
	if n < 1 {
		n = 1
	}
	return n * base
}

// alignDown returns the start of the bucket of width step containing t.
func alignDown(t time.Time, step time.Duration) time.Time {
	d := t.Sub(seriesOrigin)
	r := d % step
	if r < 0 {
		r += step
	}
	return t.Add(-r).UTC()
}

// seriesWindow returns the start of the first bucket of a series of range rng
// ending with the (partial) bucket containing now. The series spans at most
// rng and holds at most maxPoints buckets.
func seriesWindow(now time.Time, rng, step time.Duration) time.Time {
	n := int64(rng / step)
	if n > maxPoints {
		n = maxPoints
	}
	if n < 1 {
		n = 1
	}
	return alignDown(now, step).Add(-time.Duration(n-1) * step)
}

// statsWindow returns the start of the 5-minute buckets the bandwidth
// statistics are computed on. It must not reuse seriesWindow with the 5-minute
// step: its maxPoints cap (720 x 5 min = 60 h) would silently cut the 7d and
// 30d statistics to the last 2.5 days. Rollup ranges use the chart window
// start instead (aligned on a multiple of 5 minutes), so the statistics cover
// exactly the charted period; raw ranges (<= 6 h, at most 72 buckets) use the
// 5-minute buckets of the range.
func statsWindow(now time.Time, rng, step time.Duration) time.Time {
	if usesRollups(rng) {
		return seriesWindow(now, rng, step)
	}
	return seriesWindow(now, rng, rollupStep)
}
