package ddos

import (
	"context"
	"time"

	"github.com/M4xyll/InfraDash/internal/server/db"
)

// summaryCounters are the scalar figures of the summary.
type summaryCounters struct {
	Active, Last24h, Last30d, IPsUnderAttack int
	MaxPeakBps30d                            *int64
	ProtectedIPs                             int
}

// loadSummaryCounters computes the counters; the WHERE clause keeps the scan
// on recent or active rows (indexes on status and started_at).
func loadSummaryCounters(ctx context.Context, q db.Querier, now time.Time) (summaryCounters, error) {
	var c summaryCounters
	since24h, since30d := now.Add(-24*time.Hour), now.Add(-30*24*time.Hour)
	err := q.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE status = 'active'),
		       count(*) FILTER (WHERE started_at >= $1),
		       count(*) FILTER (WHERE started_at >= $2),
		       count(DISTINCT ip) FILTER (WHERE status = 'active'),
		       max(peak_bps) FILTER (WHERE started_at >= $2)
		FROM ddos_events
		WHERE status = 'active' OR started_at >= $2`, since24h, since30d).
		Scan(&c.Active, &c.Last24h, &c.Last30d, &c.IPsUnderAttack, &c.MaxPeakBps30d)
	if err != nil {
		return c, err
	}
	err = q.QueryRow(ctx, `SELECT count(DISTINCT ip) FROM ddos_protected_ips`).Scan(&c.ProtectedIPs)
	return c, err
}

// loadProviders lists the configured anti-DDoS integrations.
func loadProviders(ctx context.Context, q db.Querier, types []string) ([]ProviderBrief, error) {
	rows, err := q.Query(ctx, `
		SELECT id::text, name, type, status, last_sync_at, sync_interval_seconds
		FROM integrations WHERE type = ANY($1::text[])
		ORDER BY lower(name), id`, types)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ProviderBrief, 0)
	for rows.Next() {
		var p ProviderBrief
		if err := rows.Scan(&p.ID, &p.Name, &p.Type, &p.Status, &p.LastSyncAt, &p.SyncIntervalSeconds); err != nil {
			return nil, err
		}
		if p.LastSyncAt != nil {
			t := p.LastSyncAt.UTC()
			p.LastSyncAt = &t
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// dayAggregate is the raw timeline row of one UTC day.
type dayAggregate struct {
	Attacks int
	PeakBps *int64
}

// loadTimeline aggregates attacks started since `since` per UTC day
// (keys formatted YYYY-MM-DD).
func loadTimeline(ctx context.Context, q db.Querier, since time.Time) (map[string]dayAggregate, error) {
	rows, err := q.Query(ctx, `
		SELECT to_char((started_at AT TIME ZONE 'UTC')::date, 'YYYY-MM-DD'), count(*), max(peak_bps)
		FROM ddos_events WHERE started_at >= $1
		GROUP BY 1`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]dayAggregate{}
	for rows.Next() {
		var (
			day string
			agg dayAggregate
		)
		if err := rows.Scan(&day, &agg.Attacks, &agg.PeakBps); err != nil {
			return nil, err
		}
		out[day] = agg
	}
	return out, rows.Err()
}
