package monitoring

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/internal/server/db"
)

// assetSignalRow is an asset with its stored status and current signals.
type assetSignalRow struct {
	ID, Kind, Name string
	Status, Reason string
	Signals        assetSignals
}

// signalsSelect gathers every asset's signals in one set-based query: the
// active agent (online per db.AgentOnlineSQL; "pending" while the server
// has been up for less than the agent's offline threshold, see
// assetSignals.AgentPending), the up/down counts of enabled monitors, and
// whether an enabled maintenance window covers now (UTC).
var signalsSelect = `
SELECT a.id, a.kind, a.name, a.status, a.status_reason, NOT a.monitoring, a.maintenance, a.discovered_state,
       ag.id IS NOT NULL,
       COALESCE(` + db.AgentOnlineSQL("ag") + `, false),
       COALESCE(ag.id IS NOT NULL AND NOT ` + db.AgentOnlineSQL("ag") + `
                AND $1::timestamptz > now() - make_interval(secs => ag.report_interval_seconds * 3 + 5), false),
       COALESCE(m.enabled, 0), COALESCE(m.up, 0), COALESCE(m.down, 0),
       COALESCE(EXISTS (
           SELECT 1 FROM maintenance_windows w
           WHERE w.asset_id = a.id AND w.enabled
             AND (   (extract(dow from now())::int = ANY (w.weekdays)
                      AND minute_of_day(now()) >= w.start_minute
                      AND minute_of_day(now()) < w.start_minute + w.duration_minutes)
                  OR (w.start_minute + w.duration_minutes > 1440          -- wraps past midnight
                      AND extract(dow from now() - interval '1 day')::int = ANY (w.weekdays)
                      AND minute_of_day(now()) + 1440 < w.start_minute + w.duration_minutes))
       ), false)
FROM assets a
LEFT JOIN agents ag ON ag.asset_id = a.id AND ag.status = 'active'
LEFT JOIN (
    SELECT asset_id,
           count(*) AS enabled,
           count(*) FILTER (WHERE status = 'up') AS up,
           count(*) FILTER (WHERE status = 'down') AS down
    FROM monitors
    WHERE enabled AND asset_id IS NOT NULL
    GROUP BY asset_id
) m ON m.asset_id = a.id`

// loadAssetSignals returns the signals of every asset. startedAt is when
// this server process started.
func loadAssetSignals(ctx context.Context, q db.Querier, startedAt time.Time) ([]assetSignalRow, error) {
	rows, err := q.Query(ctx, signalsSelect, startedAt)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (assetSignalRow, error) {
		var x assetSignalRow
		s := &x.Signals
		err := r.Scan(&x.ID, &x.Kind, &x.Name, &x.Status, &x.Reason, &s.MonitoringDisabled, &s.Maintenance, &s.DiscoveredState,
			&s.HasAgent, &s.AgentOnline, &s.AgentPending, &s.MonitorsEnabled, &s.MonitorsUp, &s.MonitorsDown,
			&s.InWindow)
		return x, err
	})
}

// assetStatusChange is a computed status differing from the stored one.
type assetStatusChange struct {
	ID, Kind, Name         string
	FromStatus, FromReason string
	ToStatus, Reason       string
}

// applyAssetStatuses writes changed statuses in one statement: rows are
// only updated when their stored status/reason still match what was read
// (compare-and-set), status_changed_at moves only on a real status change,
// and those transitions are recorded in status_events. It returns the ids
// actually updated.
func applyAssetStatuses(ctx context.Context, q db.Querier, changes []assetStatusChange) (map[string]bool, error) {
	n := len(changes)
	ids, fromS, fromR, toS, reasons := make([]string, n), make([]string, n), make([]string, n), make([]string, n), make([]string, n)
	for i, c := range changes {
		ids[i], fromS[i], fromR[i], toS[i], reasons[i] = c.ID, c.FromStatus, c.FromReason, c.ToStatus, c.Reason
	}
	rows, err := q.Query(ctx, `
		WITH c AS (
			SELECT * FROM unnest($1::uuid[], $2::text[], $3::text[], $4::text[], $5::text[])
			       AS c(id, from_status, from_reason, to_status, reason)
		), upd AS (
			UPDATE assets a
			SET status = c.to_status,
			    status_reason = c.reason,
			    status_changed_at = CASE WHEN a.status <> c.to_status THEN now() ELSE a.status_changed_at END
			FROM c
			WHERE a.id = c.id AND a.status = c.from_status AND a.status_reason = c.from_reason
			RETURNING a.id, c.from_status, c.to_status, c.reason
		), ev AS (
			INSERT INTO status_events (asset_id, from_status, to_status, reason)
			SELECT id, from_status, to_status, reason FROM upd WHERE from_status <> to_status
		)
		SELECT id FROM upd`, ids, fromS, fromR, toS, reasons)
	if err != nil {
		return nil, err
	}
	applied, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(applied))
	for _, id := range applied {
		out[id] = true
	}
	return out, nil
}
