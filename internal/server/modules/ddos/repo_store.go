package ddos

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/db"
)

// assetForIP resolves the asset owning an address or block: the IPAM address
// assigned to an asset, else the most specific subnet routed to an asset
// (e.g. a failover block routed to a server). expr is a fixed SQL expression
// (a positional parameter or a column), never user input.
func assetForIP(expr string) string {
	return `COALESCE(
		(SELECT a.asset_id FROM ip_addresses a
		  WHERE a.address = ` + expr + ` AND a.asset_id IS NOT NULL LIMIT 1),
		(SELECT s.routed_to_asset_id FROM ip_subnets s
		  WHERE s.cidr >>= ` + expr + ` AND s.routed_to_asset_id IS NOT NULL
		  ORDER BY masklen(s.cidr) DESC LIMIT 1))`
}

var (
	sqlInsertEvent = `
		INSERT INTO ddos_events (integration_id, external_id, ip, asset_id, status, vector,
		                         peak_bps, peak_pps, started_at, ended_at, details)
		VALUES ($1, $2, $3::inet, ` + assetForIP("$3::inet") + `, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id::text`

	// The asset is re-resolved while the attack is active (IPAM may have
	// changed); ended attacks keep the asset they hit.
	sqlUpdateEvent = `
		UPDATE ddos_events SET
			status = $2, vector = $3, peak_bps = $4, peak_pps = $5,
			started_at = $6, ended_at = $7, details = $8,
			asset_id = CASE WHEN $2 = 'active' THEN ` + assetForIP("ddos_events.ip") + ` ELSE asset_id END,
			updated_at = CASE WHEN $9::boolean THEN now() ELSE updated_at END
		WHERE id = $1`

	sqlUpsertProtected = `
		INSERT INTO ddos_protected_ips (integration_id, ip, asset_id, mitigation, under_attack, updated_at)
		VALUES ($1, $2::inet, ` + assetForIP("$2::inet") + `, $3, $4, now())
		ON CONFLICT (integration_id, ip) DO UPDATE SET
			asset_id = EXCLUDED.asset_id, mitigation = EXCLUDED.mitigation,
			under_attack = EXCLUDED.under_attack, updated_at = now()`
)

// lockIntegration serialises writes of one integration (scheduler sync,
// manual sync and webhooks may overlap). An advisory lock avoids locking the
// integrations row, which the integrations module updates after each sync.
func lockIntegration(ctx context.Context, tx pgx.Tx, integrationID string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "ddos:"+integrationID)
	return err
}

// selectEventForUpdate loads the event (integration, external id); ok=false
// when it does not exist yet.
func selectEventForUpdate(ctx context.Context, tx pgx.Tx, integrationID, externalID string) (id string, st eventState, ok bool, err error) {
	err = tx.QueryRow(ctx, `
		SELECT id::text, status, vector, peak_bps, peak_pps, started_at, ended_at, details
		FROM ddos_events WHERE integration_id = $1 AND external_id = $2
		FOR UPDATE`, integrationID, externalID).
		Scan(&id, &st.Status, &st.Vector, &st.PeakBps, &st.PeakPps, &st.StartedAt, &st.EndedAt, &st.Details)
	if db.IsNoRows(err) {
		return "", st, false, nil
	}
	if err != nil {
		return "", st, false, err
	}
	st.StartedAt = st.StartedAt.UTC()
	if st.EndedAt != nil {
		t := st.EndedAt.UTC()
		st.EndedAt = &t
	}
	if st.Details == nil {
		st.Details = map[string]any{}
	}
	return id, st, true, nil
}

func insertEvent(ctx context.Context, tx pgx.Tx, integrationID, externalID, ip string, st eventState) (string, error) {
	var id string
	err := tx.QueryRow(ctx, sqlInsertEvent, integrationID, externalID, ip, st.Status, st.Vector,
		st.PeakBps, st.PeakPps, st.StartedAt, st.EndedAt, detailsOrEmpty(st.Details)).Scan(&id)
	return id, err
}

func updateEvent(ctx context.Context, tx pgx.Tx, id string, st eventState, dirty bool) error {
	_, err := tx.Exec(ctx, sqlUpdateEvent, id, st.Status, st.Vector, st.PeakBps, st.PeakPps,
		st.StartedAt, st.EndedAt, detailsOrEmpty(st.Details), dirty)
	return err
}

// endMissingEvents ends the integration's active events whose external id is
// not in seen and returns their ids.
func endMissingEvents(ctx context.Context, tx pgx.Tx, integrationID string, seen []string, now time.Time) ([]string, error) {
	rows, err := tx.Query(ctx, `
		UPDATE ddos_events
		SET status = 'ended', ended_at = GREATEST($3::timestamptz, started_at), updated_at = now()
		WHERE integration_id = $1 AND status = 'active' AND NOT (external_id = ANY($2::text[]))
		RETURNING id::text`, integrationID, nonNil(seen), now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func upsertProtected(ctx context.Context, tx pgx.Tx, integrationID string, p ProtectedObservation) error {
	_, err := tx.Exec(ctx, sqlUpsertProtected, integrationID, p.IP, p.Mitigation, p.UnderAttack)
	return err
}

// deleteMissingProtected removes the integration's protected IPs not in keep.
func deleteMissingProtected(ctx context.Context, tx pgx.Tx, integrationID string, keep []string) error {
	_, err := tx.Exec(ctx, `
		DELETE FROM ddos_protected_ips
		WHERE integration_id = $1 AND NOT (ip = ANY($2::text[]::inet[]))`, integrationID, nonNil(keep))
	return err
}

// refreshUnderAttack recomputes under_attack for the integration's protected
// IPs: reported under attack in this batch, or containing one of its active
// events (an attacked address inside a protected block).
func refreshUnderAttack(ctx context.Context, tx pgx.Tx, integrationID string, reported []string) error {
	_, err := tx.Exec(ctx, `
		UPDATE ddos_protected_ips p
		SET under_attack = x.flag, updated_at = now()
		FROM (
			SELECT q.ip, (q.ip = ANY($2::text[]::inet[]) OR EXISTS (
				SELECT 1 FROM ddos_events e
				WHERE e.integration_id = q.integration_id AND e.status = 'active' AND e.ip <<= q.ip)) AS flag
			FROM ddos_protected_ips q WHERE q.integration_id = $1
		) x
		WHERE p.integration_id = $1 AND p.ip = x.ip AND p.under_attack <> x.flag`,
		integrationID, nonNil(reported))
	return err
}

// activeEvent is an ongoing attack, as needed by providers that derive ids.
type activeEvent struct {
	ExternalID string
	StartedAt  time.Time
}

// activeEventsByIP returns the integration's active events keyed by IP (the
// oldest wins when several are active on the same address).
func (s *Store) activeEventsByIP(ctx context.Context, integrationID string) (map[string]activeEvent, error) {
	rows, err := s.db.Query(ctx, `
		SELECT host(ip), external_id, started_at FROM ddos_events
		WHERE integration_id = $1 AND status = 'active'
		ORDER BY started_at DESC`, integrationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]activeEvent{}
	for rows.Next() {
		var ip string
		var ev activeEvent
		if err := rows.Scan(&ip, &ev.ExternalID, &ev.StartedAt); err != nil {
			return nil, err
		}
		ev.StartedAt = ev.StartedAt.UTC()
		out[ip] = ev
	}
	return out, rows.Err()
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func detailsOrEmpty(d map[string]any) map[string]any {
	if d == nil {
		return map[string]any{}
	}
	return d
}
