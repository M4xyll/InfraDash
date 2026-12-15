package seed

import (
	"context"
	"iter"
)

// seriesOnServer lists the metric series whose asset exists on the server.
func (b *Backfill) seriesOnServer() []MetricSeries {
	var out []MetricSeries
	for _, s := range b.P.MetricSeries(b.Anchor) {
		if b.id(s.Key) != "" {
			out = append(out, s)
		}
	}
	return out
}

func (b *Backfill) rollups(ctx context.Context) (int64, error) {
	cols := []string{"asset_id", "bucket", "samples", "cpu_pct_avg", "cpu_pct_max", "mem_used_avg", "mem_total",
		"disk_used_avg", "disk_total", "net_rx_bps_avg", "net_rx_bps_max", "net_tx_bps_avg", "net_tx_bps_max"}
	from := b.Anchor.Add(-RollupHistory)
	next, stop := pullAll(b.seriesOnServer(), func(s MetricSeries) iter.Seq[[]any] {
		id := b.id(s.Key)
		return func(yield func([]any) bool) {
			for r := range s.Rollups(from, b.Anchor) {
				if !yield([]any{id, r.Bucket, r.Samples, r.CPUAvg, r.CPUMax, r.MemAvg, nullable(r.MemTotal > 0, r.MemTotal),
					nullable(r.Host, r.DiskAvg), nullable(r.Host, r.DiskTotal), r.RxAvg, r.RxMax, r.TxAvg, r.TxMax}) {
					return
				}
			}
		}
	})
	defer stop()
	return b.copyThenInsert(ctx, "metric_rollups", cols, "(asset_id, bucket)", &rowSource{next: next})
}

func (b *Backfill) samples(ctx context.Context) (int64, error) {
	cols := []string{"asset_id", "ts", "cpu_pct", "mem_used", "mem_total", "swap_used", "disk_used", "disk_total",
		"load1", "net_rx_bps", "net_tx_bps", "uptime_s"}
	from := b.Anchor.Add(-RawHistory)
	next, stop := pullAll(b.seriesOnServer(), func(s MetricSeries) iter.Seq[[]any] {
		id := b.id(s.Key)
		return func(yield func([]any) bool) {
			for t, v := range s.Raw(from, b.Anchor) {
				if !yield([]any{id, t, v.CPU, v.MemUsed, nullable(v.MemTotal > 0, v.MemTotal), nullable(v.Host, v.SwapUsed),
					nullable(v.Host, v.DiskUsed), nullable(v.Host, v.DiskTotal), nullable(v.Host, v.Load1),
					v.Rx, v.Tx, v.Uptime}) {
					return
				}
			}
		}
	})
	defer stop()
	return b.copyThenInsert(ctx, "metric_samples", cols, "(asset_id, ts)", &rowSource{next: next})
}

func (b *Backfill) monitorResults(ctx context.Context) (int64, error) {
	var mons []*Monitor
	for i := range b.P.Monitors {
		if b.id(b.P.Monitors[i].Key) != "" {
			mons = append(mons, &b.P.Monitors[i])
		}
	}
	next, stop := pullAll(mons, func(m *Monitor) iter.Seq[[]any] {
		id := b.id(m.Key)
		return func(yield func([]any) bool) {
			for r := range m.Results(b.Anchor) {
				if !yield([]any{id, r.TS, r.OK, nullable(r.OK, float32(r.Latency)), r.Error}) {
					return
				}
			}
		}
	})
	defer stop()
	return b.copyThenInsert(ctx, "monitor_results", []string{"monitor_id", "ts", "ok", "latency_ms", "error"},
		"(monitor_id, ts)", &rowSource{next: next})
}

// pullAll chains the row sequences of every item into one pull function.
func pullAll[T any](items []T, rows func(T) iter.Seq[[]any]) (func() ([]any, bool), func()) {
	seq := func(yield func([]any) bool) {
		for _, it := range items {
			for r := range rows(it) {
				if !yield(r) {
					return
				}
			}
		}
	}
	next, stop := iter.Pull(seq)
	return next, stop
}
