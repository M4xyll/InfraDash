package monitoring

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/apitypes"
	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

// monitorSelect selects a monitor with its asset reference. Latencies are
// rounded in SQL so float32 storage noise never reaches the API.
const monitorSelect = `
SELECT m.id, m.asset_id, a.kind, a.name, a.status,
       m.name, m.type, m.target, m.port, m.interval_seconds, m.timeout_ms, m.failure_threshold,
       m.http_method, m.expected_status, m.http_keyword, m.verify_tls, m.enabled,
       m.status, m.consecutive_failures, m.last_checked_at,
       round(m.last_latency_ms::numeric, 2)::float8, m.last_error, m.status_changed_at,
       m.created_at, m.updated_at
FROM monitors m
LEFT JOIN assets a ON a.id = m.asset_id`

func scanMonitor(row pgx.Row) (Monitor, error) {
	var m Monitor
	var assetID, assetKind, assetName, assetStatus *string
	err := row.Scan(&m.ID, &assetID, &assetKind, &assetName, &assetStatus,
		&m.Name, &m.Type, &m.Target, &m.Port, &m.IntervalSeconds, &m.TimeoutMS, &m.FailureThreshold,
		&m.HTTPMethod, &m.ExpectedStatus, &m.HTTPKeyword, &m.VerifyTLS, &m.Enabled,
		&m.Status, &m.ConsecutiveFailures, &m.LastCheckedAt,
		&m.LastLatencyMS, &m.LastError, &m.StatusChangedAt,
		&m.CreatedAt, &m.UpdatedAt)
	if err != nil {
		return Monitor{}, err
	}
	if assetID != nil && assetKind != nil {
		m.Asset = &apitypes.AssetRef{ID: *assetID, Kind: *assetKind, Name: deref(assetName), Status: deref(assetStatus)}
	}
	m.LastCheckedAt = utcPtr(m.LastCheckedAt)
	m.StatusChangedAt = utcPtr(m.StatusChangedAt)
	m.CreatedAt, m.UpdatedAt = m.CreatedAt.UTC(), m.UpdatedAt.UTC()
	return m, nil
}

// buildMonitorWhere returns the WHERE clause of GET /monitors and its args.
func buildMonitorWhere(f monitorFilter) (string, []any) {
	var conds []string
	var args []any
	add := func(format string, arg any) {
		args = append(args, arg)
		conds = append(conds, fmt.Sprintf(format, len(args)))
	}
	if f.AssetID != "" {
		add(`m.asset_id = $%d`, f.AssetID)
	}
	if f.Status != "" {
		add(`m.status = $%d`, f.Status)
	}
	if f.Type != "" {
		add(`m.type = $%d`, f.Type)
	}
	if f.Q != "" {
		add(`(m.name ILIKE $%[1]d OR m.target ILIKE $%[1]d)`, likePattern(f.Q))
	}
	if len(conds) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

// likePattern escapes LIKE metacharacters and wraps q in wildcards.
func likePattern(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(q) + "%"
}

func listMonitors(ctx context.Context, q db.Querier, f monitorFilter, p httpx.Page) ([]Monitor, int, error) {
	where, args := buildMonitorWhere(f)
	var total int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM monitors m`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, p.Limit, p.Offset)
	query := fmt.Sprintf(`%s%s ORDER BY lower(m.name), m.id LIMIT $%d OFFSET $%d`,
		monitorSelect, where, len(args)-1, len(args))
	rows, err := q.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Monitor, error) { return scanMonitor(r) })
	if err != nil {
		return nil, 0, err
	}
	if err := fillUptime(ctx, q, items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// getMonitor loads one monitor with its uptime; 404 when missing.
func getMonitor(ctx context.Context, q db.Querier, id string) (Monitor, error) {
	m, err := scanMonitor(q.QueryRow(ctx, monitorSelect+` WHERE m.id = $1`, id))
	if db.IsNoRows(err) {
		return Monitor{}, httpx.NotFound("Monitor")
	}
	if err != nil {
		return Monitor{}, err
	}
	one := []Monitor{m}
	if err := fillUptime(ctx, q, one); err != nil {
		return Monitor{}, err
	}
	return one[0], nil
}

// lockMonitor loads a monitor and locks its row for the transaction.
func lockMonitor(ctx context.Context, tx pgx.Tx, id string) (Monitor, error) {
	m, err := scanMonitor(tx.QueryRow(ctx, monitorSelect+` WHERE m.id = $1 FOR UPDATE OF m`, id))
	if db.IsNoRows(err) {
		return Monitor{}, httpx.NotFound("Monitor")
	}
	return m, err
}

// fillUptime sets uptime_24h / uptime_7d of every monitor with one
// aggregated query (null when there is no result in the window).
func fillUptime(ctx context.Context, q db.Querier, items []Monitor) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]string, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	rows, err := q.Query(ctx, `
		SELECT monitor_id,
		       100.0 * avg(ok::int) FILTER (WHERE ts > now() - interval '24 hours'),
		       100.0 * avg(ok::int)
		FROM monitor_results
		WHERE monitor_id = ANY($1::uuid[]) AND ts > now() - interval '7 days'
		GROUP BY monitor_id`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	byID := make(map[string]int, len(items))
	for i := range items {
		byID[items[i].ID] = i
	}
	for rows.Next() {
		var id string
		var d1, d7 *float64
		if err := rows.Scan(&id, &d1, &d7); err != nil {
			return err
		}
		if i, ok := byID[id]; ok {
			items[i].Uptime24h, items[i].Uptime7d = roundPtr(d1, 3), roundPtr(d7, 3)
		}
	}
	return rows.Err()
}

// insertMonitor stores a new monitor and returns its id.
func insertMonitor(ctx context.Context, q db.Querier, c *monitorConfig, status string) (string, error) {
	var id string
	err := q.QueryRow(ctx, `
		INSERT INTO monitors (asset_id, name, type, target, port, interval_seconds, timeout_ms,
		                      failure_threshold, http_method, expected_status, http_keyword,
		                      verify_tls, enabled, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		RETURNING id`,
		c.AssetID, c.Name, c.Type, c.Target, c.Port, c.IntervalSeconds, c.TimeoutMS,
		c.FailureThreshold, c.HTTPMethod, c.ExpectedStatus, c.HTTPKeyword,
		c.VerifyTLS, c.Enabled, status).Scan(&id)
	return id, err
}

// updateMonitorConfig overwrites the editable fields of a monitor.
func updateMonitorConfig(ctx context.Context, q db.Querier, id string, c *monitorConfig) error {
	_, err := q.Exec(ctx, `
		UPDATE monitors SET asset_id = $2, name = $3, type = $4, target = $5, port = $6,
		       interval_seconds = $7, timeout_ms = $8, failure_threshold = $9, http_method = $10,
		       expected_status = $11, http_keyword = $12, verify_tls = $13, enabled = $14,
		       updated_at = now()
		WHERE id = $1`,
		id, c.AssetID, c.Name, c.Type, c.Target, c.Port, c.IntervalSeconds, c.TimeoutMS,
		c.FailureThreshold, c.HTTPMethod, c.ExpectedStatus, c.HTTPKeyword, c.VerifyTLS, c.Enabled)
	return err
}

// setMonitorStatus records an administrative status change (pause/resume):
// status, reset failure counter and transition time.
func setMonitorStatus(ctx context.Context, q db.Querier, id, status string, at time.Time) error {
	_, err := q.Exec(ctx, `
		UPDATE monitors SET status = $2, consecutive_failures = 0, status_changed_at = $3
		WHERE id = $1`, id, status, at)
	return err
}

// deleteMonitorRow deletes a monitor (results and events cascade).
func deleteMonitorRow(ctx context.Context, q db.Querier, id string) (bool, error) {
	tag, err := q.Exec(ctx, `DELETE FROM monitors WHERE id = $1`, id)
	return tag.RowsAffected() == 1, err
}

// assetExists reports whether an asset exists. A concurrent deletion is
// still caught by the foreign key (mapped to 422 by the service).
func assetExists(ctx context.Context, q db.Querier, id string) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM assets WHERE id = $1)`, id).Scan(&ok)
	return ok, err
}

// listEnabledSchedule returns every enabled monitor for the scheduler.
func listEnabledSchedule(ctx context.Context, q db.Querier) ([]schedItem, error) {
	rows, err := q.Query(ctx, `SELECT id, interval_seconds FROM monitors WHERE enabled`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (schedItem, error) {
		var it schedItem
		var secs int
		err := r.Scan(&it.ID, &secs)
		it.Interval = time.Duration(secs) * time.Second
		return it, err
	})
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// roundPtr rounds *v to the given number of decimals (nil stays nil).
func roundPtr(v *float64, decimals int) *float64 {
	if v == nil {
		return nil
	}
	p := math.Pow10(decimals)
	r := math.Round(*v*p) / p
	return &r
}
