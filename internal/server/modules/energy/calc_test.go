package energy

import (
	"math"
	"testing"
	"time"
)

func approx(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9*math.Max(1, math.Abs(want)) {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func at(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestIntegrateConstantWithinHour(t *testing.T) {
	got := integrate(point{at("2026-12-01T10:00:00Z"), 300}, point{at("2026-12-01T10:01:00Z"), 300}, time.Hour)
	if len(got) != 1 {
		t.Fatalf("%d slices", len(got))
	}
	approx(t, "wh", got[0].wh, 5) // 300 W for one minute
	approx(t, "seconds", got[0].seconds, 60)
	if !got[0].hour.Equal(at("2026-12-01T10:00:00Z")) {
		t.Errorf("hour %v", got[0].hour)
	}
}

func TestIntegrateRampAcrossHour(t *testing.T) {
	// 100 W → 220 W over 2 minutes, crossing 11:00 after 30 s.
	got := integrate(point{at("2026-12-01T10:59:30Z"), 100}, point{at("2026-12-01T11:01:30Z"), 220}, time.Hour)
	if len(got) != 2 {
		t.Fatalf("%d slices", len(got))
	}
	// Power at 11:00 is 130 W: first slice (100+130)/2 × 30 s, second (130+220)/2 × 90 s.
	approx(t, "wh[0]", got[0].wh, 115*30.0/3600)
	approx(t, "wh[1]", got[1].wh, 175*90.0/3600)
	approx(t, "seconds[0]", got[0].seconds, 30)
	approx(t, "seconds[1]", got[1].seconds, 90)
	// The split never changes the total: (100+220)/2 × 120 s.
	approx(t, "total", got[0].wh+got[1].wh, 160*120.0/3600)
	if !got[1].hour.Equal(at("2026-12-01T11:00:00Z")) {
		t.Errorf("hour %v", got[1].hour)
	}
}

func TestIntegrateRefusals(t *testing.T) {
	p := point{at("2026-12-01T10:00:00Z"), 100}
	if integrate(p, p, time.Hour) != nil {
		t.Error("zero interval integrated")
	}
	if integrate(p, point{p.ts.Add(-time.Second), 100}, time.Hour) != nil {
		t.Error("backwards interval integrated")
	}
	if integrate(p, point{p.ts.Add(4 * time.Minute), 100}, maxGap(time.Minute)) != nil {
		t.Error("gap longer than three intervals bridged")
	}
	if integrate(p, point{p.ts.Add(3 * time.Minute), 100}, maxGap(time.Minute)) == nil {
		t.Error("two lost readings should still be bridged")
	}
}

func TestIntegrateLongSpanManyHours(t *testing.T) {
	got := integrate(point{at("2026-12-01T10:30:00Z"), 60}, point{at("2026-12-01T13:15:00Z"), 60}, 4*time.Hour)
	if len(got) != 4 {
		t.Fatalf("%d slices", len(got))
	}
	var secs float64
	for _, s := range got {
		secs += s.seconds
	}
	approx(t, "seconds", secs, 2*3600+45*60)
}

func TestMonthOf(t *testing.T) {
	w := monthOf(at("2026-02-14T23:59:00+02:00")) // 21:59 UTC
	if !w.start.Equal(at("2026-02-01T00:00:00Z")) || !w.end.Equal(at("2026-03-01T00:00:00Z")) {
		t.Fatalf("got %v – %v", w.start, w.end)
	}
	p := monthOf(at("2026-01-10T00:00:00Z")).previous()
	if !p.start.Equal(at("2025-12-01T00:00:00Z")) || !p.end.Equal(at("2026-01-01T00:00:00Z")) {
		t.Fatalf("previous %v – %v", p.start, p.end)
	}
	approx(t, "elapsed", monthOf(at("2026-04-16T00:00:00Z")).elapsedPct(at("2026-04-16T00:00:00Z")), 50)
}

func ptr[T any](v T) *T { return &v }

func TestForecastFullCoverage(t *testing.T) {
	// April: 30 days. Tracked since the start, 15 days measured at a steady 100 W.
	month := monthOf(at("2026-04-01T00:00:00Z"))
	now := at("2026-04-16T00:00:00Z")
	res := forecast(forecastInput{
		now: now, month: month,
		measuredWh: 100 * 24 * 15, coveredSeconds: 15 * 86400,
		trackedFrom: ptr(month.start), avgWatts: ptr(100.0),
	})
	approx(t, "forecast", res.forecastWh, 100*24*30)
	approx(t, "projected", res.projectedWh, 100*24*15)
	approx(t, "coverage", *res.coveragePct, 100)
}

func TestForecastFillsPastGaps(t *testing.T) {
	month := monthOf(at("2026-04-01T00:00:00Z"))
	now := at("2026-04-11T00:00:00Z")
	// 10 days elapsed, but the BMC answered for 9 of them only.
	res := forecast(forecastInput{
		now: now, month: month,
		measuredWh: 200 * 24 * 9, coveredSeconds: 9 * 86400,
		trackedFrom: ptr(month.start), avgWatts: ptr(200.0),
	})
	approx(t, "forecast", res.forecastWh, 200*24*30)
	approx(t, "coverage", *res.coveragePct, 90)
}

func TestForecastStartsWhenTrackingStarts(t *testing.T) {
	month := monthOf(at("2026-04-01T00:00:00Z"))
	from := at("2026-04-21T00:00:00Z") // source added on the 21st
	res := forecast(forecastInput{
		now: at("2026-04-26T00:00:00Z"), month: month,
		measuredWh: 50 * 24 * 5, coveredSeconds: 5 * 86400,
		trackedFrom: &from, avgWatts: ptr(50.0),
	})
	// The 20 days before the source existed are not invented.
	approx(t, "forecast", res.forecastWh, 50*24*10)
	approx(t, "coverage", *res.coveragePct, 100)
}

func TestForecastWithoutProjection(t *testing.T) {
	month := monthOf(at("2026-04-01T00:00:00Z"))
	now := at("2026-04-11T00:00:00Z")
	in := forecastInput{now: now, month: month, measuredWh: 1000, coveredSeconds: 3600, trackedFrom: ptr(month.start)}
	if res := forecast(in); res.forecastWh != 1000 || res.projectedWh != 0 {
		t.Errorf("no average: %+v", res)
	}
	in.avgWatts, in.trackedFrom = ptr(100.0), nil
	if res := forecast(in); res.forecastWh != 1000 {
		t.Errorf("untracked server projected: %+v", res)
	}
	// Coverage before anything elapsed is unknown, not 0 % or NaN.
	in.now = month.start
	if res := forecast(in); res.coveragePct != nil {
		t.Errorf("coverage at month start: %v", *res.coveragePct)
	}
}

func TestAverageWatts(t *testing.T) {
	if got := averageWatts(150, 3600, nil); got == nil || *got != 150 {
		t.Errorf("one hour at 150 W: %v", got)
	}
	live := 42.0
	if got := averageWatts(1, 60, &live); got != &live {
		t.Errorf("too little coverage should fall back to the live reading")
	}
	if averageWatts(0, 0, nil) != nil {
		t.Error("nothing known")
	}
}
