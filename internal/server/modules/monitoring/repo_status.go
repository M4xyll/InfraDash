package monitoring

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/apitypes"
	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

// buildEventWhere returns the WHERE clause of GET /status/events. The
// asset filter also matches transitions of the asset's monitors, so the
// asset page shows one coherent history.
func buildEventWhere(f statusEventFilter) (string, []any) {
	var conds []string
	var args []any
	add := func(format string, arg any) {
		args = append(args, arg)
		conds = append(conds, fmt.Sprintf(format, len(args)))
	}
	if f.AssetID != "" {
		add(`(se.asset_id = $%[1]d OR se.monitor_id IN (SELECT id FROM monitors WHERE asset_id = $%[1]d))`, f.AssetID)
	}
	if f.MonitorID != "" {
		add(`se.monitor_id = $%d`, f.MonitorID)
	}
	if f.From != nil {
		add(`se.occurred_at >= $%d`, *f.From)
	}
	if f.To != nil {
		add(`se.occurred_at <= $%d`, *f.To)
	}
	if len(conds) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

// listStatusEvents returns transitions newest first. A monitor transition
// carries the monitor's asset as its asset reference.
func listStatusEvents(ctx context.Context, q db.Querier, f statusEventFilter, p httpx.Page) ([]StatusEvent, int, error) {
	where, args := buildEventWhere(f)
	var total int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM status_events se`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, p.Limit, p.Offset)
	rows, err := q.Query(ctx, fmt.Sprintf(`
		SELECT se.id, a.id, a.kind, a.name, a.status, mo.id, mo.name,
		       se.from_status, se.to_status, se.reason, se.occurred_at
		FROM status_events se
		LEFT JOIN monitors mo ON mo.id = se.monitor_id
		LEFT JOIN assets a ON a.id = COALESCE(se.asset_id, mo.asset_id)
		%s
		ORDER BY se.occurred_at DESC, se.id DESC
		LIMIT $%d OFFSET $%d`, where, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (StatusEvent, error) {
		var e StatusEvent
		var aID, aKind, aName, aStatus, mID, mName *string
		if err := r.Scan(&e.ID, &aID, &aKind, &aName, &aStatus, &mID, &mName,
			&e.FromStatus, &e.ToStatus, &e.Reason, &e.OccurredAt); err != nil {
			return e, err
		}
		if aID != nil {
			e.Asset = &apitypes.AssetRef{ID: *aID, Kind: deref(aKind), Name: deref(aName), Status: deref(aStatus)}
		}
		if mID != nil {
			e.Monitor = &apitypes.NamedRef{ID: *mID, Name: deref(mName)}
		}
		e.OccurredAt = e.OccurredAt.UTC()
		return e, nil
	})
	return items, total, err
}

// loadStatusCounts fills the asset, monitor and agent counters of the
// summary in one round trip.
func loadStatusCounts(ctx context.Context, q db.Querier, s *StatusSummary) error {
	rows, err := q.Query(ctx, `
		SELECT 'asset', status, count(*) FROM assets GROUP BY status
		UNION ALL
		SELECT 'monitor', status, count(*) FROM monitors GROUP BY status
		UNION ALL
		SELECT 'agent', CASE WHEN `+db.AgentOnlineSQL("ag")+` THEN 'online' ELSE 'offline' END, count(*)
		FROM agents ag WHERE ag.status = 'active' GROUP BY 2`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, status string
		var n int
		if err := rows.Scan(&kind, &status, &n); err != nil {
			return err
		}
		switch kind {
		case "asset":
			s.Assets[status] += n
			s.Assets["total"] += n
		case "monitor":
			s.Monitors[status] += n
			s.Monitors["total"] += n
		case "agent":
			s.Agents.Total += n
			if status == "online" {
				s.Agents.Online += n
			} else {
				s.Agents.Offline += n
			}
		}
	}
	return rows.Err()
}
