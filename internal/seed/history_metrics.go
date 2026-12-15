package seed

import (
	"iter"
	"math"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
)

// History windows: rollups cover the month the dashboards chart, raw
// samples the last hours (the API serves raw points up to 6 h ranges).
const (
	RollupHistory = 30 * 24 * time.Hour
	RawHistory    = 6 * time.Hour
	RawStep       = 10 * time.Second
	RollupStep    = 5 * time.Minute
	// rollupProbes is how many points are drawn per bucket to compute the
	// avg/max (the stored sample count stays the 30 an agent would send).
	rollupProbes = 6
)

// Sample is one stored metric sample; Host says whether the host-only
// columns (swap, disk, load) are set, as for an agent's own report, or null,
// as for a guest or container reported by its host.
type Sample struct {
	CPU                         float64
	MemUsed, MemTotal, SwapUsed int64
	DiskUsed, DiskTotal         int64
	Load1                       float64
	Rx, Tx                      int64
	Uptime                      int64
	Host                        bool
}

// Rollup is one 5-minute bucket of metric_rollups.
type Rollup struct {
	Bucket                     time.Time
	Samples                    int
	CPUAvg, CPUMax             float64
	MemAvg, MemTotal           int64
	DiskAvg, DiskTotal         int64
	RxAvg, RxMax, TxAvg, TxMax int64
	Host                       bool
}

// MetricSeries is the metric history of one asset: who reports it decides
// the columns, its agent going offline ends it.
type MetricSeries struct {
	Key         string // plan key of the asset
	From, Until time.Time
	at          func(t time.Time) Sample
}

// At returns the sample of the series at t.
func (s MetricSeries) At(t time.Time) Sample { return s.at(t) }

// MetricSeries lists the assets that have metrics and how to draw them.
// Assets without a reporter (VPS/VDS without an agent, stopped guests,
// exited containers) have none, like on a real instance.
func (p *Plan) MetricSeries(anchor time.Time) []MetricSeries {
	var out []MetricSeries
	start := func(age time.Duration) time.Time { return anchor.Add(-min(age, RollupHistory)) }
	until := func(a AgentSpec) time.Time { return anchor.Add(-a.OfflineFor) }
	own := map[string]bool{}
	for _, h := range p.AgentHosts() {
		own[h.Host.Key] = true
		age := 2 * RollupHistory
		if h.Server != nil {
			age = h.Server.Age
		} else if h.VM != nil {
			age = h.VM.Age
		}
		out = append(out, MetricSeries{Key: h.Host.Key, From: start(age), Until: until(h.Host.Agent),
			at: func(t time.Time) Sample { m, _ := p.hostMetrics(h, t, anchor, nil); return hostSample(m) }})
	}
	nodes := map[string]*Server{}
	for i := range p.Servers {
		nodes[p.Servers[i].Key] = &p.Servers[i]
	}
	for i := range p.VMs {
		v := &p.VMs[i]
		node := nodes[v.Parent]
		if own[v.Key] || !v.Discovered || !v.Running() || node == nil || !node.Agent.Enabled {
			continue
		}
		out = append(out, MetricSeries{Key: v.Key, From: start(v.Age), Until: until(node.Agent),
			at: func(t time.Time) Sample { return guestSample(guestMetrics(v, t, anchor, nil)) }})
	}
	hosts := map[string]*Host{}
	for _, h := range p.AgentHosts() {
		hosts[h.Host.Key] = h.Host
	}
	for _, c := range p.Containers {
		h, ok := hosts[c.Host]
		if !ok || c.State != "running" {
			continue
		}
		out = append(out, MetricSeries{Key: c.Key, From: start(c.Age), Until: until(h.Agent),
			at: func(t time.Time) Sample { return guestSample(containerMetrics(c, t, anchor)) }})
	}
	return out
}

func hostSample(m protocol.HostMetrics) Sample {
	return Sample{CPU: math.Min(m.CPUPercent, 100), MemUsed: int64(m.MemoryUsed), MemTotal: int64(m.MemoryTotal),
		SwapUsed: int64(m.SwapUsed), DiskUsed: int64(m.DiskUsed), DiskTotal: int64(m.DiskTotal), Load1: m.Load1,
		Rx: int64(m.NetRxBps), Tx: int64(m.NetTxBps), Uptime: int64(m.UptimeSeconds), Host: true}
}

func guestSample(g protocol.GuestReport) Sample {
	return Sample{CPU: math.Min(g.CPUPercent, 100), MemUsed: int64(g.MemoryUsed), MemTotal: int64(g.MemoryTotal),
		Rx: int64(g.NetRxBps), Tx: int64(g.NetTxBps), Uptime: int64(g.UptimeSeconds)}
}

// Raw yields the 10-second samples of the series in [from, to).
func (s MetricSeries) Raw(from, to time.Time) iter.Seq2[time.Time, Sample] {
	from, to = later(from, s.From), earlier(to, s.Until)
	return func(yield func(time.Time, Sample) bool) {
		for t := ceilTo(from, RawStep); t.Before(to); t = t.Add(RawStep) {
			if !yield(t, s.at(t)) {
				return
			}
		}
	}
}

// Rollups yields the complete 5-minute buckets of the series in [from, to).
func (s MetricSeries) Rollups(from, to time.Time) iter.Seq[Rollup] {
	from, to = later(from, s.From), earlier(to, s.Until)
	return func(yield func(Rollup) bool) {
		for b := ceilTo(from, RollupStep); !b.Add(RollupStep).After(to); b = b.Add(RollupStep) {
			if !yield(s.rollup(b)) {
				return
			}
		}
	}
}

func (s MetricSeries) rollup(bucket time.Time) Rollup {
	r := Rollup{Bucket: bucket, Samples: int(RollupStep / RawStep)}
	var cpu, mem, disk, rx, tx float64
	step := RollupStep / rollupProbes
	for i := range rollupProbes {
		v := s.at(bucket.Add(step/2 + time.Duration(i)*step))
		cpu, mem, disk, rx, tx = cpu+v.CPU, mem+float64(v.MemUsed), disk+float64(v.DiskUsed), rx+float64(v.Rx), tx+float64(v.Tx)
		r.CPUMax, r.RxMax, r.TxMax = math.Max(r.CPUMax, v.CPU), max(r.RxMax, v.Rx), max(r.TxMax, v.Tx)
		r.MemTotal, r.DiskTotal, r.Host = v.MemTotal, v.DiskTotal, v.Host
	}
	n := float64(rollupProbes)
	r.CPUAvg = round2(cpu / n)
	r.MemAvg, r.DiskAvg = int64(mem/n), int64(disk/n)
	r.RxAvg, r.TxAvg = int64(rx/n), int64(tx/n)
	return r
}

// ceilTo rounds t up to a multiple of d (counted from midnight UTC, like
// the server's date_bin origin 2000-01-01, so 5-minute buckets line up).
func ceilTo(t time.Time, d time.Duration) time.Time {
	f := t.Truncate(d)
	if f.Before(t) {
		f = f.Add(d)
	}
	return f.UTC()
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
