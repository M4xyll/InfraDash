package energy

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/internal/server/apitypes"
	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// sourceRow is a source as stored, with its server.
type sourceRow struct {
	AssetID       string
	Type          string
	Enabled       bool
	PollInterval  int
	ConfigRaw     []byte
	SecretsEnc    []byte
	Status        string
	LastError     string
	LastReadingAt *time.Time
	LastWatts     *float64
	CreatedAt     time.Time
	UpdatedAt     time.Time

	Asset      apitypes.AssetRef
	LocationID *string
}

// interval is the poll interval of the source.
func (s sourceRow) interval() time.Duration { return time.Duration(s.PollInterval) * time.Second }

// config decodes the stored config of the source.
func (s sourceRow) config() (sourceConfig, error) {
	var c sourceConfig
	var dst any
	switch s.Type {
	case TypeRedfish:
		c.redfish = &redfishConfig{}
		dst = c.redfish
	case TypeIPMI:
		c.ipmi = &ipmiConfig{}
		dst = c.ipmi
	case TypeManual:
		c.manual = &manualConfig{}
		dst = c.manual
	default:
		return c, nil
	}
	if err := json.Unmarshal(s.ConfigRaw, dst); err != nil {
		return sourceConfig{}, fmt.Errorf("decode %s config: %w", s.Type, err)
	}
	return c, nil
}

const sourceSelect = `
SELECT s.asset_id, s.type, s.enabled, s.poll_interval_seconds, s.config, s.secrets_enc,
       s.status, s.last_error, s.last_reading_at, s.last_watts, s.created_at, s.updated_at,
       a.kind, a.name, a.status, a.location_id
  FROM energy_sources s
  JOIN assets a ON a.id = s.asset_id`

func scanSource(row pgx.Row) (sourceRow, error) {
	var s sourceRow
	err := row.Scan(&s.AssetID, &s.Type, &s.Enabled, &s.PollInterval, &s.ConfigRaw, &s.SecretsEnc,
		&s.Status, &s.LastError, &s.LastReadingAt, &s.LastWatts, &s.CreatedAt, &s.UpdatedAt,
		&s.Asset.Kind, &s.Asset.Name, &s.Asset.Status, &s.LocationID)
	s.Asset.ID = s.AssetID
	return s, err
}

func errSourceNotFound() error { return httpx.NotFound("Energy source") }

// getSource loads the source of a server (row-locked with forUpdate).
func getSource(ctx context.Context, q db.Querier, assetID string, forUpdate bool) (sourceRow, error) {
	sql := sourceSelect + ` WHERE s.asset_id = $1`
	if forUpdate {
		sql += ` FOR UPDATE OF s`
	}
	s, err := scanSource(q.QueryRow(ctx, sql, assetID))
	if db.IsNoRows(err) {
		return sourceRow{}, errSourceNotFound()
	}
	return s, err
}

// listSources loads every source.
func listSources(ctx context.Context, q db.Querier) ([]sourceRow, error) {
	rows, err := q.Query(ctx, sourceSelect+` ORDER BY lower(a.name), s.asset_id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (sourceRow, error) { return scanSource(r) })
}

// assetBrief is the server a source is configured for.
type assetBrief struct {
	Ref        apitypes.AssetRef
	LocationID *string
}

// getAsset loads an asset (404 when unknown), locking it against deletion
// while a source is written.
func getAsset(ctx context.Context, q db.Querier, id string) (assetBrief, error) {
	var a assetBrief
	err := q.QueryRow(ctx, `SELECT id, kind, name, status, location_id FROM assets WHERE id = $1 FOR SHARE`, id).
		Scan(&a.Ref.ID, &a.Ref.Kind, &a.Ref.Name, &a.Ref.Status, &a.LocationID)
	if db.IsNoRows(err) {
		return a, httpx.NotFound("Asset")
	}
	return a, err
}

// upsertSource creates or replaces the source of a server. Any change resets
// the status to pending until the next reading.
func upsertSource(ctx context.Context, q db.Querier, s *sourceRow) error {
	return q.QueryRow(ctx, `
		INSERT INTO energy_sources (asset_id, type, enabled, poll_interval_seconds, config, secrets_enc)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (asset_id) DO UPDATE SET
		    type = EXCLUDED.type, enabled = EXCLUDED.enabled,
		    poll_interval_seconds = EXCLUDED.poll_interval_seconds,
		    config = EXCLUDED.config, secrets_enc = EXCLUDED.secrets_enc,
		    status = 'pending', last_error = '', updated_at = now()
		RETURNING status, last_error, last_reading_at, last_watts, created_at, updated_at`,
		s.AssetID, s.Type, s.Enabled, s.PollInterval, s.ConfigRaw, s.SecretsEnc,
	).Scan(&s.Status, &s.LastError, &s.LastReadingAt, &s.LastWatts, &s.CreatedAt, &s.UpdatedAt)
}

// deleteSource removes the source of a server (its energy history stays).
func deleteSource(ctx context.Context, q db.Querier, assetID string) error {
	tag, err := q.Exec(ctx, `DELETE FROM energy_sources WHERE asset_id = $1`, assetID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errSourceNotFound()
	}
	return nil
}

// outletRow is a mapped outlet with its PDU's name.
type outletRow struct {
	AssetID string
	PDUID   string
	PDUName string
	Outlet  int
}

// listOutlets returns the outlets of the given servers (all when nil), by
// server, ordered by PDU name then outlet.
func listOutlets(ctx context.Context, q db.Querier, assetIDs []string) (map[string][]outletRow, error) {
	rows, err := q.Query(ctx, `
		SELECT o.asset_id, o.pdu_id, p.name, o.outlet
		  FROM energy_source_outlets o
		  JOIN energy_pdus p ON p.id = o.pdu_id
		 WHERE $1::uuid[] IS NULL OR o.asset_id = ANY ($1)
		 ORDER BY lower(p.name), o.outlet`, assetIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]outletRow{}
	for rows.Next() {
		var o outletRow
		if err := rows.Scan(&o.AssetID, &o.PDUID, &o.PDUName, &o.Outlet); err != nil {
			return nil, err
		}
		out[o.AssetID] = append(out[o.AssetID], o)
	}
	return out, rows.Err()
}

// replaceOutlets sets the outlets of a server. An outlet already feeding
// another server is a conflict; an unknown PDU a validation error.
func replaceOutlets(ctx context.Context, tx pgx.Tx, assetID string, outlets []outletRequest) error {
	if _, err := tx.Exec(ctx, `DELETE FROM energy_source_outlets WHERE asset_id = $1`, assetID); err != nil {
		return err
	}
	for i, o := range outlets {
		var owner *string
		err := tx.QueryRow(ctx, `
			SELECT (SELECT a.name FROM energy_source_outlets x JOIN assets a ON a.id = x.asset_id
			         WHERE x.pdu_id = p.id AND x.outlet = $2)
			  FROM energy_pdus p WHERE p.id = $1 FOR SHARE OF p`, o.PDUID, o.Outlet).Scan(&owner)
		if db.IsNoRows(err) {
			return httpx.FieldError(fmt.Sprintf("outlets.%d.pdu_id", i), "is not a known PDU")
		}
		if err != nil {
			return err
		}
		if owner != nil {
			return httpx.Conflict(fmt.Sprintf("Outlet %d of this PDU already feeds %s", o.Outlet, *owner))
		}
		if _, err := tx.Exec(ctx, `INSERT INTO energy_source_outlets (asset_id, pdu_id, outlet) VALUES ($1, $2, $3)`,
			assetID, o.PDUID, o.Outlet); err != nil {
			if db.IsUniqueViolation(err) {
				return httpx.Conflict(fmt.Sprintf("Outlet %d of this PDU already feeds another server", o.Outlet))
			}
			return err
		}
	}
	return nil
}
