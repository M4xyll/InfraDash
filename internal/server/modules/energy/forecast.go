package energy

import (
	"math"
	"time"
)

// monthWindow is a UTC calendar month [start, end). Months follow UTC like
// every other day/month aggregate of the API.
type monthWindow struct {
	start, end time.Time
}

// monthOf returns the UTC month containing t.
func monthOf(t time.Time) monthWindow {
	t = t.UTC()
	start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	return monthWindow{start: start, end: start.AddDate(0, 1, 0)}
}

// previous returns the month before w.
func (w monthWindow) previous() monthWindow {
	return monthWindow{start: w.start.AddDate(0, -1, 0), end: w.start}
}

// elapsedPct is the share of the month elapsed at now (0..100).
func (w monthWindow) elapsedPct(now time.Time) float64 {
	total := w.end.Sub(w.start).Seconds()
	done := clampDuration(now.Sub(w.start), 0, w.end.Sub(w.start)).Seconds()
	return done / total * 100
}

// forecastInput is what the monthly forecast of one server is computed from.
type forecastInput struct {
	now   time.Time
	month monthWindow
	// measuredWh and coveredSeconds sum the month's hourly rows so far.
	measuredWh     float64
	coveredSeconds float64
	// trackedFrom is when tracking started for this month: the earlier of
	// the source's creation and its first reading of the month. nil when
	// the server is not tracked any more (no enabled source): nothing is
	// projected for it.
	trackedFrom *time.Time
	// avgWatts is the draw the uncovered time is assumed to have; nil when
	// unknown (no recent reading), which projects nothing.
	avgWatts *float64
}

// forecastResult is the month projection of one server.
type forecastResult struct {
	// forecastWh = measured + projected: the expected energy of the whole
	// month (from trackedFrom on).
	forecastWh  float64
	projectedWh float64
	// coveragePct is the share of the tracked time elapsed so far that the
	// readings account for; nil when no time has elapsed.
	coveragePct *float64
}

// forecast projects the month: the measured energy plus the average draw over
// every tracked second the readings do not cover — the rest of the month and
// the past gaps (a BMC that did not answer for an hour still had a server
// drawing power behind it). Time before tracking started is not invented.
func forecast(in forecastInput) forecastResult {
	res := forecastResult{forecastWh: in.measuredWh}
	from := in.month.start
	if in.trackedFrom != nil && in.trackedFrom.After(from) {
		from = *in.trackedFrom
	}
	if elapsed := clampDuration(in.now.Sub(from), 0, in.month.end.Sub(from)); elapsed > 0 {
		pct := math.Min(100, in.coveredSeconds/elapsed.Seconds()*100)
		res.coveragePct = &pct
	}
	if in.trackedFrom == nil || in.avgWatts == nil || !from.Before(in.month.end) {
		return res
	}
	uncovered := in.month.end.Sub(from).Seconds() - in.coveredSeconds
	if uncovered > 0 {
		res.projectedWh = *in.avgWatts * uncovered / 3600
		res.forecastWh += res.projectedWh
	}
	return res
}

// minAverageCoverage is the reading time below which an average draw is not
// trusted for projecting a month.
const minAverageCoverage = 15 * time.Minute

// averageWatts returns the mean draw over wh accumulated in coveredSeconds,
// falling back to the live reading when too little was covered.
func averageWatts(wh, coveredSeconds float64, live *float64) *float64 {
	if coveredSeconds >= minAverageCoverage.Seconds() {
		avg := wh / coveredSeconds * 3600
		return &avg
	}
	return live
}

func clampDuration(d, lo, hi time.Duration) time.Duration {
	return max(lo, min(d, hi))
}
