package telemetry

import (
	"context"
	"time"
)

// rollupSQL aggregates raw samples of [$1, $2) into 5-minute rollups. The
// upsert makes it idempotent: re-running over the same closed buckets
// rewrites identical rows, so the job can safely re-process a lookback
// window to catch up after downtime.
const rollupSQL = `
	INSERT INTO metric_rollups (asset_id, bucket, samples, cpu_pct_avg, cpu_pct_max, mem_used_avg, mem_total,
	                            disk_used_avg, disk_total, net_rx_bps_avg, net_rx_bps_max,
	                            net_tx_bps_avg, net_tx_bps_max)
	SELECT asset_id, date_bin(interval '5 minutes', ts, ` + seriesOriginSQL + `) AS bucket, count(*),
	       avg(cpu_pct), max(cpu_pct), round(avg(mem_used))::bigint, max(mem_total),
	       round(avg(disk_used))::bigint, max(disk_total),
	       round(avg(net_rx_bps))::bigint, max(net_rx_bps), round(avg(net_tx_bps))::bigint, max(net_tx_bps)
	  FROM metric_samples
	 WHERE ts >= $1 AND ts < $2
	 GROUP BY 1, 2
	ON CONFLICT (asset_id, bucket) DO UPDATE SET
	       samples = EXCLUDED.samples, cpu_pct_avg = EXCLUDED.cpu_pct_avg, cpu_pct_max = EXCLUDED.cpu_pct_max,
	       mem_used_avg = EXCLUDED.mem_used_avg, mem_total = EXCLUDED.mem_total,
	       disk_used_avg = EXCLUDED.disk_used_avg, disk_total = EXCLUDED.disk_total,
	       net_rx_bps_avg = EXCLUDED.net_rx_bps_avg, net_rx_bps_max = EXCLUDED.net_rx_bps_max,
	       net_tx_bps_avg = EXCLUDED.net_tx_bps_avg, net_tx_bps_max = EXCLUDED.net_tx_bps_max`

// rollup aggregates the closed buckets of [from, to); both bounds must be
// aligned on 5 minutes. Returns the number of rollup rows written.
func (r *repository) rollup(ctx context.Context, from, to time.Time) (int64, error) {
	tag, err := r.db.Exec(ctx, rollupSQL, from, to)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// deleteSamplesBefore deletes up to limit raw samples older than cutoff.
// Batches keep each statement (and its locks and WAL burst) small.
func (r *repository) deleteSamplesBefore(ctx context.Context, cutoff time.Time, limit int) (int64, error) {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM metric_samples
		 WHERE ctid = ANY (ARRAY(SELECT ctid FROM metric_samples WHERE ts < $1 LIMIT $2))`, cutoff, limit)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// deleteRollupsBefore deletes up to limit rollups older than cutoff.
func (r *repository) deleteRollupsBefore(ctx context.Context, cutoff time.Time, limit int) (int64, error) {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM metric_rollups
		 WHERE ctid = ANY (ARRAY(SELECT ctid FROM metric_rollups WHERE bucket < $1 LIMIT $2))`, cutoff, limit)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
