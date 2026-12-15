package proxmox

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func counters(ref string, uptime, netIn, netOut, diskRead, diskWrite uint64) GuestCounters {
	return GuestCounters{
		Ref: ref, Node: "pve1", State: "running", CPUFraction: 0.25, CPUs: 2,
		Mem: 1 << 30, MaxMem: 2 << 30, NetIn: netIn, NetOut: netOut,
		DiskRead: diskRead, DiskWrite: diskWrite, Uptime: uptime,
	}
}

func TestRateTrackerMath(t *testing.T) {
	var rt RateTracker // zero value must be usable
	t0 := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)

	first := rt.Update([]GuestCounters{counters("vm", 1000, 1_000, 2_000, 3_000, 4_000)}, t0)
	if len(first) != 1 {
		t.Fatalf("got %d reports", len(first))
	}
	r := first[0]
	if r.NetRxBps != 0 || r.NetTxBps != 0 || r.DiskReadBps != 0 || r.DiskWriteBps != 0 {
		t.Errorf("first sample must have zero rates: %+v", r)
	}
	if r.ExternalRef != "vm" || r.State != "running" || r.CPUPercent != 25 || r.MemoryUsed != 1<<30 ||
		r.MemoryTotal != 2<<30 || r.UptimeSeconds != 1000 {
		t.Errorf("static fields = %+v", r)
	}

	// 10 s later (by uptime): +1_250_000 B in = 1 Mbit/s, +2_500_000 B out = 2 Mbit/s.
	second := rt.Update([]GuestCounters{counters("vm", 1010, 1_251_000, 2_502_000, 3_000+10_000, 4_000+20_000)}, t0.Add(10*time.Second))[0]
	if second.NetRxBps != 1_000_000 || second.NetTxBps != 2_000_000 || second.DiskReadBps != 8_000 || second.DiskWriteBps != 16_000 {
		t.Errorf("rates = %+v", second)
	}
}

func TestRateTrackerUsesUptimeAsInterval(t *testing.T) {
	var rt RateTracker
	t0 := time.Unix(1_700_000_000, 0)
	rt.Update([]GuestCounters{counters("vm", 500, 0, 0, 0, 0)}, t0)
	// The wall clock says 12 s, but Proxmox sampled 10 s apart: use 10 s.
	r := rt.Update([]GuestCounters{counters("vm", 510, 1_250_000, 0, 0, 0)}, t0.Add(12*time.Second))[0]
	if r.NetRxBps != 1_000_000 {
		t.Errorf("NetRxBps = %d, want 1000000", r.NetRxBps)
	}
}

func TestRateTrackerWallClockFallback(t *testing.T) {
	var rt RateTracker
	t0 := time.Unix(1_700_000_000, 0)
	rt.Update([]GuestCounters{counters("ct", 0, 0, 0, 0, 0)}, t0)
	r := rt.Update([]GuestCounters{counters("ct", 0, 500_000, 0, 0, 0)}, t0.Add(4*time.Second))[0]
	if r.NetRxBps != 1_000_000 {
		t.Errorf("NetRxBps = %d, want 1000000", r.NetRxBps)
	}
}

func TestRateTrackerStaleSampleRepeatsRates(t *testing.T) {
	var rt RateTracker
	t0 := time.Unix(1_700_000_000, 0)
	rt.Update([]GuestCounters{counters("vm", 100, 0, 0, 0, 0)}, t0)
	a := rt.Update([]GuestCounters{counters("vm", 110, 1_250_000, 0, 0, 0)}, t0.Add(10*time.Second))[0]
	// Same pvestatd sample served again 5 s later: repeat, don't report 0.
	b := rt.Update([]GuestCounters{counters("vm", 110, 1_250_000, 0, 0, 0)}, t0.Add(15*time.Second))[0]
	if a.NetRxBps != 1_000_000 || b.NetRxBps != 1_000_000 {
		t.Fatalf("rates = %d then %d, want 1000000 twice", a.NetRxBps, b.NetRxBps)
	}
	// Next real sample: computed against the baseline kept at uptime 110.
	c := rt.Update([]GuestCounters{counters("vm", 120, 3_750_000, 0, 0, 0)}, t0.Add(20*time.Second))[0]
	if c.NetRxBps != 2_000_000 {
		t.Errorf("after stale sample NetRxBps = %d, want 2000000", c.NetRxBps)
	}
	// Frozen data for longer than maxStaleHold: rates drop to zero.
	d := rt.Update([]GuestCounters{counters("vm", 120, 3_750_000, 0, 0, 0)}, t0.Add(20*time.Second+maxStaleHold))[0]
	if d.NetRxBps != 0 {
		t.Errorf("frozen data NetRxBps = %d, want 0", d.NetRxBps)
	}
}

func TestRateTrackerCounterResetAndRestart(t *testing.T) {
	var rt RateTracker
	t0 := time.Unix(1_700_000_000, 0)
	rt.Update([]GuestCounters{counters("vm", 1000, 10_000_000, 10_000_000, 10_000_000, 10_000_000)}, t0)

	// Counter reset (netin went down) while uptime progressed: that counter is 0,
	// the others are still computed.
	r := rt.Update([]GuestCounters{counters("vm", 1010, 5, 10_000_000+1_250_000, 10_000_000, 10_000_000)}, t0.Add(10*time.Second))[0]
	if r.NetRxBps != 0 || r.NetTxBps != 1_000_000 {
		t.Errorf("after reset: %+v", r)
	}

	// Restart: uptime went backwards, every rate is 0 even if counters grew.
	r = rt.Update([]GuestCounters{counters("vm", 5, 50_000_000, 50_000_000, 50_000_000, 50_000_000)}, t0.Add(20*time.Second))[0]
	if r.NetRxBps != 0 || r.NetTxBps != 0 || r.DiskReadBps != 0 || r.DiskWriteBps != 0 {
		t.Errorf("after restart: %+v", r)
	}
	// And the restart sample becomes the new baseline.
	r = rt.Update([]GuestCounters{counters("vm", 15, 50_000_000+1_250_000, 50_000_000, 50_000_000, 50_000_000)}, t0.Add(30*time.Second))[0]
	if r.NetRxBps != 1_000_000 {
		t.Errorf("after new baseline: %+v", r)
	}
}

func TestRateTrackerStoppedGuests(t *testing.T) {
	var rt RateTracker
	t0 := time.Unix(1_700_000_000, 0)
	stopped := counters("vm", 0, 0, 0, 0, 0)
	stopped.State, stopped.CPUFraction = "stopped", 0
	rt.Update([]GuestCounters{stopped}, t0)
	// Started between two calls: first running sample is a new baseline.
	r := rt.Update([]GuestCounters{counters("vm", 8, 9_000_000, 9_000_000, 0, 0)}, t0.Add(10*time.Second))[0]
	if r.NetRxBps != 0 || r.State != "running" {
		t.Errorf("first running sample: %+v", r)
	}
	r = rt.Update([]GuestCounters{stopped}, t0.Add(20*time.Second))[0]
	if r.NetRxBps != 0 || r.State != "stopped" || r.CPUPercent != 0 {
		t.Errorf("stopped: %+v", r)
	}
}

func TestRateTrackerForgetsAndDedups(t *testing.T) {
	var rt RateTracker
	t0 := time.Unix(1_700_000_000, 0)
	rt.Update([]GuestCounters{counters("a", 10, 0, 0, 0, 0), counters("b", 10, 0, 0, 0, 0)}, t0)
	out := rt.Update([]GuestCounters{counters("a", 20, 1_250_000, 0, 0, 0), counters("a", 20, 0, 0, 0, 0), {Ref: ""}}, t0.Add(10*time.Second))
	if len(out) != 1 || out[0].ExternalRef != "a" || out[0].NetRxBps != 1_000_000 {
		t.Fatalf("out = %+v", out)
	}
	if _, ok := rt.prev["b"]; ok {
		t.Error("guest b should have been forgotten")
	}
	// b comes back: treated as a first sample.
	out = rt.Update([]GuestCounters{counters("b", 30, 99_999_999, 0, 0, 0)}, t0.Add(20*time.Second))
	if out[0].NetRxBps != 0 {
		t.Errorf("reappearing guest must start from zero: %+v", out[0])
	}
}

func TestRateTrackerClockGoingBackwards(t *testing.T) {
	var rt RateTracker
	t0 := time.Unix(1_700_000_000, 0)
	rt.Update([]GuestCounters{counters("ct", 0, 0, 0, 0, 0)}, t0)
	r := rt.Update([]GuestCounters{counters("ct", 0, 1_000, 0, 0, 0)}, t0.Add(-time.Second))[0]
	if r.NetRxBps != 0 {
		t.Errorf("negative interval must give 0: %+v", r)
	}
}

func TestCPUPercentClamp(t *testing.T) {
	for in, want := range map[float64]float64{0: 0, -0.2: 0, 0.5: 50, 1: 100, 1.3: 100} {
		if got := cpuPercent(in); got != want {
			t.Errorf("cpuPercent(%v) = %v, want %v", in, got, want)
		}
	}
}

func TestBitsPerSecond(t *testing.T) {
	if bitsPerSecond(10, 5, 1) != 0 || bitsPerSecond(0, 10, 0) != 0 || bitsPerSecond(0, 10, -1) != 0 {
		t.Error("invalid inputs must give 0")
	}
	if got := bitsPerSecond(0, 3, 2); got != 12 {
		t.Errorf("bitsPerSecond = %d, want 12", got)
	}
	if got := bitsPerSecond(0, ^uint64(0), 1e-9); got != ^uint64(0) {
		t.Errorf("overflow not clamped: %d", got)
	}
}

func TestRateTrackerConcurrentUse(t *testing.T) {
	rt := NewRateTracker()
	t0 := time.Unix(1_700_000_000, 0)
	var wg sync.WaitGroup
	for w := 0; w < 8; w++ {
		wg.Go(func() {
			for i := 0; i < 50; i++ {
				live := []GuestCounters{counters(fmt.Sprintf("vm-%d", w), uint64(100+i), uint64(i)*1000, 0, 0, 0)}
				rt.Update(live, t0.Add(time.Duration(i)*time.Second))
			}
		})
	}
	wg.Wait()
}
