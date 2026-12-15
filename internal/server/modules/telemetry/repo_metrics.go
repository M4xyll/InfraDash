package telemetry

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// assetExists reports whether an asset exists.
func (r *repository) assetExists(ctx context.Context, id string) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM assets WHERE id = $1)`, id).Scan(&ok)
	return ok, err
}

// rawSeriesSQL bins raw samples of one asset ($1) into buckets of $2 seconds
// starting at $3.
const rawSeriesSQL = `
	SELECT date_bin($2::int * interval '1 second', ts, ` + seriesOriginSQL + `) AS b,
	       avg(cpu_pct)::float8, round(avg(mem_used))::bigint, max(mem_total),
	       round(avg(disk_used))::bigint, max(disk_total),
	       round(avg(net_rx_bps))::bigint, round(avg(net_tx_bps))::bigint, avg(load1)::float8
	  FROM metric_samples
	 WHERE asset_id = $1 AND ts >= $3
	 GROUP BY b ORDER BY b`

// fiveMinuteUnionSQL yields the 5-minute buckets of one asset ($1) since $2:
// the rollups, completed by raw samples newer than the last rollup (the
// rollup job only processes closed buckets, so the freshest minutes would be
// missing otherwise).
const fiveMinuteUnionSQL = `
	WITH roll AS (
	    SELECT bucket, samples, cpu_pct_avg::float8 AS cpu, mem_used_avg::float8 AS mem_used, mem_total,
	           disk_used_avg::float8 AS disk_used, disk_total,
	           net_rx_bps_avg::float8 AS rx, net_tx_bps_avg::float8 AS tx
	      FROM metric_rollups
	     WHERE asset_id = $1 AND bucket >= $2
	), tail AS (
	    SELECT date_bin(interval '5 minutes', ts, ` + seriesOriginSQL + `) AS bucket, count(*)::int AS samples,
	           avg(cpu_pct)::float8, avg(mem_used)::float8, max(mem_total),
	           avg(disk_used)::float8, max(disk_total),
	           avg(net_rx_bps)::float8, avg(net_tx_bps)::float8
	      FROM metric_samples
	     WHERE asset_id = $1
	       AND ts >= GREATEST($2::timestamptz, COALESCE((SELECT max(bucket) FROM roll) + interval '5 minutes', $2::timestamptz))
	     GROUP BY 1
	), u AS (
	    SELECT * FROM roll UNION ALL SELECT * FROM tail
	)`

// rollupSeriesSQL re-bins the 5-minute buckets into $3-second buckets with
// sample-weighted averages. Rollups carry no load average: load1 is null.
const rollupSeriesSQL = fiveMinuteUnionSQL + `
	SELECT date_bin($3::int * interval '1 second', bucket, ` + seriesOriginSQL + `) AS b,
	       sum(cpu * samples) / NULLIF(sum(samples) FILTER (WHERE cpu IS NOT NULL), 0),
	       round(sum(mem_used * samples) / NULLIF(sum(samples) FILTER (WHERE mem_used IS NOT NULL), 0))::bigint,
	       max(mem_total),
	       round(sum(disk_used * samples) / NULLIF(sum(samples) FILTER (WHERE disk_used IS NOT NULL), 0))::bigint,
	       max(disk_total),
	       round(sum(rx * samples) / NULLIF(sum(samples) FILTER (WHERE rx IS NOT NULL), 0))::bigint,
	       round(sum(tx * samples) / NULLIF(sum(samples) FILTER (WHERE tx IS NOT NULL), 0))::bigint,
	       NULL::float8
	  FROM u
	 GROUP BY b ORDER BY b`

// assetSeries returns the metric points of an asset since from.
func (r *repository) assetSeries(ctx context.Context, assetID string, from time.Time, step time.Duration, rollups bool) ([]MetricPoint, error) {
	stepSecs := int(step / time.Second)
	var rows pgx.Rows
	var err error
	if rollups {
		rows, err = r.db.Query(ctx, rollupSeriesSQL, assetID, from, stepSecs)
	} else {
		rows, err = r.db.Query(ctx, rawSeriesSQL, assetID, stepSecs, from)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MetricPoint{}
	for rows.Next() {
		var p MetricPoint
		if err := rows.Scan(&p.TS, &p.CPUPct, &p.MemUsed, &p.MemTotal, &p.DiskUsed, &p.DiskTotal,
			&p.NetRxBps, &p.NetTxBps, &p.Load1); err != nil {
			return nil, err
		}
		p.TS = p.TS.UTC()
		out = append(out, p)
	}
	return out, rows.Err()
}

// bandwidthAssetsCTE selects the assets of a bandwidth history: one asset
// ($1) or, when $1 is NULL, every server (VM traffic already transits its
// host's uplink, summing it would double count).
const bandwidthAssetsCTE = `
	sel AS (
	    SELECT id FROM assets WHERE ($1::uuid IS NULL AND kind = 'server') OR id = $1::uuid
	)`

// bandwidthBucketsSQL returns per-5-minute totals since $2: per asset, the
// rollup averages completed by raw samples newer than its last rollup, then
// summed over the selected assets.
const bandwidthBucketsSQL = `
	WITH ` + bandwidthAssetsCTE + `,
	roll AS (
	    SELECT r.asset_id, r.bucket, r.net_rx_bps_avg::float8 AS rx, r.net_tx_bps_avg::float8 AS tx
	      FROM metric_rollups r JOIN sel ON sel.id = r.asset_id
	     WHERE r.bucket >= $2
	), last_roll AS (
	    SELECT asset_id, max(bucket) + interval '5 minutes' AS after FROM roll GROUP BY asset_id
	), tail AS (
	    SELECT s.asset_id, date_bin(interval '5 minutes', s.ts, ` + seriesOriginSQL + `) AS bucket,
	           avg(s.net_rx_bps)::float8 AS rx, avg(s.net_tx_bps)::float8 AS tx
	      FROM metric_samples s
	      JOIN sel ON sel.id = s.asset_id
	      LEFT JOIN last_roll l ON l.asset_id = s.asset_id
	     WHERE s.ts >= $2 AND (l.after IS NULL OR s.ts >= l.after)
	     GROUP BY 1, 2
	)
	SELECT bucket, COALESCE(sum(rx), 0)::float8, COALESCE(sum(tx), 0)::float8
	  FROM (SELECT * FROM roll UNION ALL SELECT * FROM tail) u
	 GROUP BY bucket ORDER BY bucket`

// bandwidthBuckets returns 5-minute bandwidth totals since from.
func (r *repository) bandwidthBuckets(ctx context.Context, assetID *string, from time.Time) ([]bwBucket, error) {
	rows, err := r.db.Query(ctx, bandwidthBucketsSQL, assetID, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []bwBucket
	for rows.Next() {
		var b bwBucket
		if err := rows.Scan(&b.TS, &b.Rx, &b.Tx); err != nil {
			return nil, err
		}
		b.TS = b.TS.UTC()
		out = append(out, b)
	}
	return out, rows.Err()
}

// bandwidthRawSQL bins raw samples into $3-second buckets since $2: per
// asset average, then summed over the selected assets.
const bandwidthRawSQL = `
	WITH ` + bandwidthAssetsCTE + `
	SELECT b, COALESCE(sum(rx), 0)::float8, COALESCE(sum(tx), 0)::float8 FROM (
	    SELECT s.asset_id, date_bin($3::int * interval '1 second', s.ts, ` + seriesOriginSQL + `) AS b,
	           avg(s.net_rx_bps) AS rx, avg(s.net_tx_bps) AS tx
	      FROM metric_samples s JOIN sel ON sel.id = s.asset_id
	     WHERE s.ts >= $2
	     GROUP BY 1, 2
	) per_asset
	 GROUP BY b ORDER BY b`

// bandwidthRawPoints returns raw-resolution bandwidth points since from.
func (r *repository) bandwidthRawPoints(ctx context.Context, assetID *string, from time.Time, step time.Duration) ([]BandwidthPoint, error) {
	rows, err := r.db.Query(ctx, bandwidthRawSQL, assetID, from, int(step/time.Second))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BandwidthPoint{}
	for rows.Next() {
		var ts time.Time
		var rx, tx float64
		if err := rows.Scan(&ts, &rx, &tx); err != nil {
			return nil, err
		}
		out = append(out, BandwidthPoint{TS: ts.UTC(), RxBps: roundI64(rx), TxBps: roundI64(tx)})
	}
	return out, rows.Err()
}

// bandwidthCandidate is a server or VM considered by the bandwidth summary.
type bandwidthCandidate struct {
	ID           string
	Kind         string
	Name         string
	Status       string
	ParentID     *string
	LocationID   *string
	CapacityMbps *int64
}

// bandwidthCandidates returns every server and VM.
func (r *repository) bandwidthCandidates(ctx context.Context) ([]bandwidthCandidate, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, kind, name, status, parent_id, location_id, bandwidth_capacity_mbps::bigint
		  FROM assets WHERE kind IN ('server', 'vm')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []bandwidthCandidate
	for rows.Next() {
		var c bandwidthCandidate
		if err := rows.Scan(&c.ID, &c.Kind, &c.Name, &c.Status, &c.ParentID, &c.LocationID, &c.CapacityMbps); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// serverCapacity is the uplink capacity of a server (nil when unknown).
type serverCapacity struct {
	ID           string
	CapacityMbps *int64
}

// serverCapacities returns every server with its capacity.
func (r *repository) serverCapacities(ctx context.Context) ([]serverCapacity, error) {
	rows, err := r.db.Query(ctx, `SELECT id, bandwidth_capacity_mbps::bigint FROM assets WHERE kind = 'server'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []serverCapacity
	for rows.Next() {
		var s serverCapacity
		if err := rows.Scan(&s.ID, &s.CapacityMbps); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
