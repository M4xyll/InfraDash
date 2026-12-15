package monitoring

import (
	"testing"
	"time"
)

func TestBucketSeconds(t *testing.T) {
	for rng, want := range map[time.Duration]float64{
		time.Hour:           5,
		24 * time.Hour:      120,
		30 * 24 * time.Hour: 3600,
	} {
		if got := bucketSeconds(rng); got != want {
			t.Errorf("%s: %v, want %v", rng, got, want)
		}
	}
}

func TestBuildResults(t *testing.T) {
	empty := buildResults(nil)
	if empty.Points == nil || len(empty.Points) != 0 || empty.UptimePct != nil || empty.AvgLatencyMS != nil {
		t.Fatalf("empty: %+v", empty)
	}
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	res := buildResults([]resultBucket{
		{TS: t0, Count: 2, OKCount: 2, LatencySum: 30, LatencyN: 2},
		{TS: t0.Add(time.Minute), Count: 2, OKCount: 1, LatencySum: 10, LatencyN: 1, LastError: "timeout"},
		{TS: t0.Add(2 * time.Minute), Count: 1, OKCount: 0, LastError: "refused"},
	})
	if len(res.Points) != 3 {
		t.Fatalf("points: %+v", res.Points)
	}
	p0, p1, p2 := res.Points[0], res.Points[1], res.Points[2]
	if !p0.OK || *p0.LatencyMS != 15 || p0.Error != "" {
		t.Errorf("p0 %+v", p0)
	}
	if p1.OK || *p1.LatencyMS != 10 || p1.Error != "timeout" {
		t.Errorf("p1 (bucket ok must require all ok) %+v", p1)
	}
	if p2.OK || p2.LatencyMS != nil || p2.Error != "refused" {
		t.Errorf("p2 %+v", p2)
	}
	if *res.UptimePct != 60 {
		t.Errorf("uptime %v", *res.UptimePct)
	}
	if *res.AvgLatencyMS != round2(40.0/3) {
		t.Errorf("avg latency %v", *res.AvgLatencyMS)
	}
}

func round2(v float64) float64 { return *roundPtr(&v, 2) }
