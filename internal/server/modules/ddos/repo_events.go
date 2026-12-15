package ddos

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/apitypes"
	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

// eventSelect is the projection scanned by scanEvent.
const eventSelect = `
	SELECT e.id::text, i.id::text, i.name, i.type, e.external_id, host(e.ip),
	       a.id::text, a.kind, a.name, a.status,
	       e.status, e.vector, e.peak_bps, e.peak_pps, e.started_at, e.ended_at, e.details
	FROM ddos_events e
	JOIN integrations i ON i.id = e.integration_id
	LEFT JOIN assets a ON a.id = e.asset_id`

func scanEvent(row pgx.Row, now time.Time) (DDoSEvent, error) {
	var (
		ev                            DDoSEvent
		assetID, assetKind, assetName *string
		assetStatus                   *string
	)
	err := row.Scan(&ev.ID, &ev.Integration.ID, &ev.Integration.Name, &ev.Integration.Type,
		&ev.ExternalID, &ev.IP, &assetID, &assetKind, &assetName, &assetStatus,
		&ev.Status, &ev.Vector, &ev.PeakBps, &ev.PeakPps, &ev.StartedAt, &ev.EndedAt, &ev.Details)
	if err != nil {
		return ev, err
	}
	ev.Asset = assetRef(assetID, assetKind, assetName, assetStatus)
	ev.StartedAt = ev.StartedAt.UTC()
	if ev.EndedAt != nil {
		t := ev.EndedAt.UTC()
		ev.EndedAt = &t
	}
	if ev.Details == nil {
		ev.Details = map[string]any{}
	}
	ev.DurationSeconds = durationSeconds(ev.StartedAt, ev.EndedAt, now)
	return ev, nil
}

// assetRef builds an AssetRef from LEFT JOIN columns (nil when no asset).
func assetRef(id, kind, name, status *string) *apitypes.AssetRef {
	if id == nil || kind == nil || name == nil || status == nil {
		return nil
	}
	return &apitypes.AssetRef{ID: *id, Kind: *kind, Name: *name, Status: *status}
}

// eventFilter holds the GET /ddos/events query parameters.
type eventFilter struct {
	Status        string
	IP            string // address or CIDR (containment)
	AssetID       string
	IntegrationID string
	From, To      *time.Time // attacks overlapping [From, To]
}

// where builds the WHERE clause with positional parameters only.
func (f eventFilter) where() (string, []any) {
	var (
		conds []string
		args  []any
	)
	add := func(cond string, v any) {
		args = append(args, v)
		conds = append(conds, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	if f.Status != "" {
		add("e.status = ?", f.Status)
	}
	if f.IP != "" {
		add("e.ip <<= ?::inet", f.IP)
	}
	if f.AssetID != "" {
		add("e.asset_id = ?::uuid", f.AssetID)
	}
	if f.IntegrationID != "" {
		add("e.integration_id = ?::uuid", f.IntegrationID)
	}
	if f.From != nil {
		add("(e.ended_at IS NULL OR e.ended_at >= ?)", *f.From)
	}
	if f.To != nil {
		add("e.started_at <= ?", *f.To)
	}
	if len(conds) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

// listEvents returns a page of events, newest first, and the total count.
func listEvents(ctx context.Context, q db.Querier, f eventFilter, p httpx.Page, now time.Time) ([]DDoSEvent, int, error) {
	where, args := f.where()
	var total int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM ddos_events e`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	n := len(args)
	args = append(args, p.Limit, p.Offset)
	rows, err := q.Query(ctx, eventSelect+where+
		` ORDER BY e.started_at DESC, e.id DESC LIMIT $`+strconv.Itoa(n+1)+` OFFSET $`+strconv.Itoa(n+2), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]DDoSEvent, 0, p.Limit)
	for rows.Next() {
		ev, err := scanEvent(rows, now)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, ev)
	}
	return items, total, rows.Err()
}

// getEvent returns one event (pgx.ErrNoRows when missing).
func getEvent(ctx context.Context, q db.Querier, id string, now time.Time) (DDoSEvent, error) {
	return scanEvent(q.QueryRow(ctx, eventSelect+` WHERE e.id = $1`, id), now)
}

// getEventsByIDs loads several events keyed by id.
func getEventsByIDs(ctx context.Context, q db.Querier, ids []string, now time.Time) (map[string]DDoSEvent, error) {
	rows, err := q.Query(ctx, eventSelect+` WHERE e.id = ANY($1::uuid[])`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]DDoSEvent, len(ids))
	for rows.Next() {
		ev, err := scanEvent(rows, now)
		if err != nil {
			return nil, err
		}
		out[ev.ID] = ev
	}
	return out, rows.Err()
}

// lastEvent returns the most recently started event (nil when none).
func lastEvent(ctx context.Context, q db.Querier, now time.Time) (*DDoSEvent, error) {
	ev, err := scanEvent(q.QueryRow(ctx, eventSelect+` ORDER BY e.started_at DESC, e.id DESC LIMIT 1`), now)
	if db.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &ev, nil
}
