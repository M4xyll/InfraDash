package seed

import (
	"math"
	"time"
)

// LoadProfile describes how a host's metrics evolve: a daily curve (peak at
// PeakHour, lowest twelve hours later), lower weekends, slow noise, fast
// jitter and occasional spikes. Values are a pure function of time, so the
// history backfill and live mode draw the very same curve.
type LoadProfile struct {
	Key              uint64
	CPUBase, CPUPeak float64 // percent at the trough and at the daily peak
	Cores            int
	MemTotal         int64
	MemBase, MemPeak float64 // used fraction
	DiskTotal        int64
	DiskUsed         float64 // used fraction now
	DiskGrowth       float64 // fraction gained over 30 days
	RxPeak, TxPeak   int64   // bits/s at the daily peak
	Trough           float64 // traffic at the trough, as a fraction of the peak
	PeakHour         float64 // UTC hour of the daily peak
	Weekend          float64 // traffic factor on Saturdays and Sundays
	Bursty           float64 // 0..1: CPU bursts (CI runners, batch jobs)
	Spikes           []Spike
}

// Spike multiplies traffic (and CPU) during a window relative to the anchor.
type Spike struct {
	Window
	Factor float64
}

// Point is one metric sample.
type Point struct {
	CPU      float64
	MemUsed  int64
	DiskUsed int64
	Load1    float64
	Rx, Tx   int64
}

// shape is the daily curve in [0, 1]: 1 at peak, 0 twelve hours away.
func shape(t time.Time, peakHour float64) float64 {
	h := float64(t.UTC().Hour()) + float64(t.UTC().Minute())/60
	v := 0.5 + 0.5*math.Cos(2*math.Pi*(h-peakHour)/24)
	return math.Pow(v, 1.6)
}

func isWeekend(t time.Time) bool {
	d := t.UTC().Weekday()
	return d == time.Saturday || d == time.Sunday
}

// spikeFactor is the traffic multiplier of the spikes active at t; spikes
// ramp up and down over a tenth of their duration.
func (p *LoadProfile) spikeFactor(t, anchor time.Time) float64 {
	f := 1.0
	for _, s := range p.Spikes {
		start := anchor.Add(-s.Ago)
		end := start.Add(s.Dur)
		if t.Before(start) || !t.Before(end) {
			continue
		}
		ramp := s.Dur / 10
		w := 1.0
		if d := t.Sub(start); d < ramp {
			w = float64(d) / float64(ramp)
		} else if d := end.Sub(t); d < ramp {
			w = float64(d) / float64(ramp)
		}
		f *= 1 + (s.Factor-1)*w
	}
	return f
}

// At returns the profile's value at t; anchor is the time spikes are
// relative to (the moment the plan was applied).
func (p *LoadProfile) At(t, anchor time.Time) Point {
	day := shape(t, p.PeakHour)
	week := 1.0
	if isWeekend(t) && p.Weekend > 0 {
		week = p.Weekend
	}
	slow := smoothNoise(p.Key, t, 47*time.Minute)
	fast := noise(p.Key^0xA5A5, t.Unix()/10)
	spike := p.spikeFactor(t, anchor)

	traffic := (p.Trough + (1-p.Trough)*day) * week * (1 + 0.14*slow + 0.06*fast) * spike
	cpu := p.CPUBase + (p.CPUPeak-p.CPUBase)*day*week
	cpu *= 1 + 0.18*slow + 0.08*fast
	if p.Bursty > 0 {
		if b := smoothNoise(p.Key^0x5A5A, t, 9*time.Minute); b > 0.35 {
			cpu += p.Bursty * 70 * (b - 0.35) / 0.65
		}
	}
	cpu *= math.Min(spike, 1.8)
	cpu = clamp(cpu, 0.3, 99.5)

	mem := p.MemBase + (p.MemPeak-p.MemBase)*day + 0.02*smoothNoise(p.Key^0x77, t, 6*time.Hour)
	mem = clamp(mem, 0.02, 0.97)

	daysAgo := clamp(anchor.Sub(t).Hours()/24, 0, 3650)
	disk := clamp(p.DiskUsed-p.DiskGrowth*daysAgo/30+0.002*slow, 0.01, 0.98)

	cores := math.Max(float64(p.Cores), 1)
	return Point{
		CPU:      round2(cpu),
		MemUsed:  int64(mem * float64(p.MemTotal)),
		DiskUsed: int64(disk * float64(p.DiskTotal)),
		Load1:    round2(cpu / 100 * cores * (1.05 + 0.15*fast)),
		Rx:       int64(math.Max(0, traffic*float64(p.RxPeak))),
		Tx:       int64(math.Max(0, traffic*float64(p.TxPeak))),
	}
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

func round2(v float64) float64 { return math.Round(v*100) / 100 }
