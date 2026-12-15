package proxmox

import (
	"math"
	"sync"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
)

// maxStaleHold bounds how long previous rates are repeated while Proxmox keeps
// serving the same sample. pvestatd refreshes guest counters about every 10 s;
// beyond this delay the data is considered frozen and rates drop to 0.
const maxStaleHold = 30 * time.Second

// RateTracker turns the cumulative counters of successive snapshots into
// rates. All rates are in bits per second (InfraDash "*_bps" convention), disk
// rates included. It is safe for concurrent use; the zero value is ready.
//
// Elapsed time: /cluster/resources serves counters and uptime from the same
// pvestatd sample, so the uptime delta is the exact sampling interval. It is
// used whenever available; the wall clock (the "at" arguments) is the fallback.
// When a call sees the very same sample as the previous one (uptime and
// counters unchanged), the previous rates are repeated instead of reporting a
// spurious 0 followed by a doubled value.
type RateTracker struct {
	mu   sync.Mutex
	prev map[string]rateState
}

// NewRateTracker returns an empty tracker.
func NewRateTracker() *RateTracker { return &RateTracker{} }

type rateState struct {
	at    time.Time     // wall clock of the baseline sample
	c     GuestCounters // baseline counters
	rates guestRates    // last rates reported for this guest
}

type guestRates struct {
	netIn, netOut, diskRead, diskWrite uint64
}

// Update records live counters observed at time at and returns one report per
// distinct guest reference, in input order. The first sample of a guest, a
// counter reset, a restart (uptime going backwards) or a guest that is not
// running yield 0 rates. Guests absent from live are forgotten.
func (t *RateTracker) Update(live []GuestCounters, at time.Time) []protocol.GuestReport {
	t.mu.Lock()
	defer t.mu.Unlock()

	next := make(map[string]rateState, len(live))
	out := make([]protocol.GuestReport, 0, len(live))
	for _, cur := range live {
		if cur.Ref == "" {
			continue
		}
		if _, dup := next[cur.Ref]; dup {
			continue
		}
		prev, seen := t.prev[cur.Ref]
		state, r := advance(prev, seen, cur, at)
		next[cur.Ref] = state
		out = append(out, guestReport(cur, r))
	}
	t.prev = next
	return out
}

// advance computes the rates for cur and the state to keep.
func advance(prev rateState, seen bool, cur GuestCounters, at time.Time) (rateState, guestRates) {
	fresh := rateState{at: at, c: cur}
	if !seen || cur.State != "running" || prev.c.State != "running" {
		return fresh, guestRates{}
	}
	if cur.Uptime > 0 && prev.c.Uptime > 0 && cur.Uptime < prev.c.Uptime {
		return fresh, guestRates{} // restarted: counters started over
	}
	wall := at.Sub(prev.at)
	if sameSample(prev.c, cur) && wall >= 0 && wall < maxStaleHold {
		return prev, prev.rates // Proxmox has not refreshed yet: keep the baseline
	}

	elapsed := wall.Seconds()
	if cur.Uptime > prev.c.Uptime && prev.c.Uptime > 0 {
		elapsed = float64(cur.Uptime - prev.c.Uptime)
	}
	r := guestRates{
		netIn:     bitsPerSecond(prev.c.NetIn, cur.NetIn, elapsed),
		netOut:    bitsPerSecond(prev.c.NetOut, cur.NetOut, elapsed),
		diskRead:  bitsPerSecond(prev.c.DiskRead, cur.DiskRead, elapsed),
		diskWrite: bitsPerSecond(prev.c.DiskWrite, cur.DiskWrite, elapsed),
	}
	fresh.rates = r
	return fresh, r
}

// sameSample reports whether two observations come from the same pvestatd
// sample (only meaningful when uptime is known).
func sameSample(a, b GuestCounters) bool {
	return a.Uptime > 0 && a.Uptime == b.Uptime &&
		a.NetIn == b.NetIn && a.NetOut == b.NetOut && a.DiskRead == b.DiskRead && a.DiskWrite == b.DiskWrite
}

// bitsPerSecond converts a byte counter delta into bits/s; a decreasing
// counter (reset/wrap) or a non-positive interval yields 0.
func bitsPerSecond(prev, cur uint64, seconds float64) uint64 {
	if cur < prev || seconds <= 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return 0
	}
	bps := math.Round(float64(cur-prev) * 8 / seconds)
	if bps >= math.MaxUint64 {
		return math.MaxUint64
	}
	return uint64(bps)
}

// guestReport assembles the protocol report of a guest.
func guestReport(c GuestCounters, r guestRates) protocol.GuestReport {
	return protocol.GuestReport{
		ExternalRef:   c.Ref,
		State:         c.State,
		CPUPercent:    cpuPercent(c.CPUFraction),
		MemoryUsed:    c.Mem,
		MemoryTotal:   c.MaxMem,
		NetRxBps:      r.netIn,
		NetTxBps:      r.netOut,
		DiskReadBps:   r.diskRead,
		DiskWriteBps:  r.diskWrite,
		UptimeSeconds: c.Uptime,
	}
}

// cpuPercent converts a 0..1 fraction to a percentage clamped to 0..100.
func cpuPercent(fraction float64) float64 {
	if math.IsNaN(fraction) || fraction <= 0 {
		return 0
	}
	return math.Min(fraction*100, 100)
}
