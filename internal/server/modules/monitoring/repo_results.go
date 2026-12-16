package monitoring

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// loadMonitor loads a monitor without uptime figures (check path).
func loadMonitor(ctx context.Context, q db.Querier, id string) (Monitor, error) {
	m, err := scanMonitor(q.QueryRow(ctx, monitorSelect+` WHERE m.id = $1`, id))
	if db.IsNoRows(err) {
		return Monitor{}, httpx.NotFound("Monitor")
	}
	return m, err
}

// insertResult stores one check result. A result at the exact same
// microsecond (manual and scheduled check colliding) is dropped.
func insertResult(ctx context.Context, q db.Querier, id string, ts time.Time, out *checkOutcome) error {
	_, err := q.Exec(ctx, `
		INSERT INTO monitor_results (monitor_id, ts, ok, latency_ms, error)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (monitor_id, ts) DO NOTHING`,
		id, ts, out.OK, out.LatencyMS, out.Error)
	return err
}

// updateMonitorAfterCheck stores the state computed from a check result.
func updateMonitorAfterCheck(ctx context.Context, q db.Querier, id string, st monitorState, changed bool, ts time.Time, out *checkOutcome) error {
	_, err := q.Exec(ctx, `
		UPDATE monitors SET status = $2, consecutive_failures = $3, last_checked_at = $4,
		       last_latency_ms = $5, last_error = $6,
		       status_changed_at = CASE WHEN $7 THEN $4 ELSE status_changed_at END
		WHERE id = $1`,
		id, st.Status, st.Failures, ts, out.LatencyMS, out.Error, changed)
	return err
}

// insertMonitorEvent records a monitor status transition.
func insertMonitorEvent(ctx context.Context, q db.Querier, id, from, to, reason string, at time.Time) error {
	_, err := q.Exec(ctx, `
		INSERT INTO status_events (monitor_id, from_status, to_status, reason, occurred_at)
		VALUES ($1, $2, $3, $4, $5)`, id, from, to, reason, at)
	return err
}

// resultBucket aggregates the results of one time bucket.
type resultBucket struct {
	TS         time.Time
	Count      int
	OKCount    int
	LatencySum float64
	LatencyN   int
	LastError  string
}

// queryResultBuckets aggregates the results of a monitor in [from, to] into
// at most maxPoints buckets of bucket seconds (index clamped so alignment
// can never produce an extra bucket).
func queryResultBuckets(ctx context.Context, q db.Querier, id string, from, to time.Time, bucket float64) ([]resultBucket, error) {
	rows, err := q.Query(ctx, `
		SELECT min(ts), count(*), count(*) FILTER (WHERE ok),
		       COALESCE(sum(latency_ms), 0)::float8, count(latency_ms),
		       COALESCE((array_agg(error ORDER BY ts DESC) FILTER (WHERE NOT ok AND error <> ''))[1], '')
		FROM monitor_results
		WHERE monitor_id = $1 AND ts >= $2 AND ts <= $3
		GROUP BY LEAST(floor(extract(epoch FROM ts - $2::timestamptz)::float8 / $4)::int, $5::int)
		ORDER BY 1`,
		id, from, to, bucket, maxPoints-1)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (resultBucket, error) {
		var b resultBucket
		err := r.Scan(&b.TS, &b.Count, &b.OKCount, &b.LatencySum, &b.LatencyN, &b.LastError)
		b.TS = b.TS.UTC()
		return b, err
	})
}

// purgeResultsBatch deletes up to limit results older than cutoff.
func purgeResultsBatch(ctx context.Context, q db.Querier, cutoff time.Time, limit int) (int64, error) {
	tag, err := q.Exec(ctx, `
		DELETE FROM monitor_results
		WHERE (monitor_id, ts) IN (
			SELECT monitor_id, ts FROM monitor_results WHERE ts < $1 LIMIT $2)`, cutoff, limit)
	return tag.RowsAffected(), err
}

// uptimeDayRow is one calendar day (UTC) of a monitor's results.
type uptimeDayRow struct {
	Day     string
	Count   int64
	DownCnt int64
}

// queryDailyUptime aggregates the results of a monitor per UTC calendar day
// in [from, to]. Days without results are absent from the slice.
func queryDailyUptime(ctx context.Context, q db.Querier, id string, from, to time.Time) ([]uptimeDayRow, error) {
	rows, err := q.Query(ctx, `
		SELECT to_char(ts AT TIME ZONE 'UTC', 'YYYY-MM-DD'), count(*),
		       count(*) FILTER (WHERE NOT ok)
		FROM monitor_results
		WHERE monitor_id = $1 AND ts >= $2 AND ts <= $3
		GROUP BY 1 ORDER BY 1`,
		id, from, to)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[uptimeDayRow])
}
