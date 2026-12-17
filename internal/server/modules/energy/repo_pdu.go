package energy

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/internal/server/apitypes"
	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

const pduColumns = `p.id, p.name, p.location_id, p.host, p.port, p.snmp_version, p.v3_username,
       p.v3_auth_protocol, p.v3_priv_protocol, p.profile, p.oid_template, p.multiplier,
       p.secrets_enc, p.notes`

// pduRecord is a stored PDU with what the API shows next to it.
type pduRecord struct {
	pduRow
	LocationName *string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func scanPDURecord(row pgx.Row) (pduRecord, error) {
	var r pduRecord
	err := row.Scan(&r.ID, &r.Name, &r.LocationID, &r.Host, &r.Port, &r.SNMPVersion, &r.V3Username,
		&r.V3AuthProtocol, &r.V3PrivProtocol, &r.Profile, &r.OIDTemplate, &r.Multiplier,
		&r.SecretsEnc, &r.Notes, &r.LocationName, &r.CreatedAt, &r.UpdatedAt)
	return r, err
}

const pduSelect = `SELECT ` + pduColumns + `, l.name, p.created_at, p.updated_at
  FROM energy_pdus p LEFT JOIN locations l ON l.id = p.location_id`

func errPDUNotFound() error { return httpx.NotFound("PDU") }

// getPDU loads a PDU (row-locked with forUpdate).
func getPDU(ctx context.Context, q db.Querier, id string, forUpdate bool) (pduRecord, error) {
	sql := pduSelect + ` WHERE p.id = $1`
	if forUpdate {
		sql += ` FOR UPDATE OF p`
	}
	r, err := scanPDURecord(q.QueryRow(ctx, sql, id))
	if db.IsNoRows(err) {
		return pduRecord{}, errPDUNotFound()
	}
	return r, err
}

// listPDURecords loads every PDU, by name.
func listPDURecords(ctx context.Context, q db.Querier) ([]pduRecord, error) {
	rows, err := q.Query(ctx, pduSelect+` ORDER BY lower(p.name), p.id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (pduRecord, error) { return scanPDURecord(r) })
}

// insertPDU stores a new PDU (the id is chosen by the caller: the secrets
// are encrypted with it as AAD before the insert).
func insertPDU(ctx context.Context, q db.Querier, p *pduRow) error {
	_, err := q.Exec(ctx, `
		INSERT INTO energy_pdus (id, name, location_id, host, port, snmp_version, v3_username,
		    v3_auth_protocol, v3_priv_protocol, profile, oid_template, multiplier, secrets_enc, notes)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
		p.ID, p.Name, p.LocationID, p.Host, p.Port, p.SNMPVersion, p.V3Username,
		p.V3AuthProtocol, p.V3PrivProtocol, p.Profile, p.OIDTemplate, p.Multiplier, p.SecretsEnc, p.Notes)
	return mapPDUWriteError(err)
}

// updatePDU replaces the stored fields of a PDU.
func updatePDU(ctx context.Context, q db.Querier, p *pduRow) error {
	_, err := q.Exec(ctx, `
		UPDATE energy_pdus SET name = $2, location_id = $3, host = $4, port = $5, snmp_version = $6,
		    v3_username = $7, v3_auth_protocol = $8, v3_priv_protocol = $9, profile = $10,
		    oid_template = $11, multiplier = $12, secrets_enc = $13, notes = $14, updated_at = now()
		 WHERE id = $1`,
		p.ID, p.Name, p.LocationID, p.Host, p.Port, p.SNMPVersion, p.V3Username,
		p.V3AuthProtocol, p.V3PrivProtocol, p.Profile, p.OIDTemplate, p.Multiplier, p.SecretsEnc, p.Notes)
	return mapPDUWriteError(err)
}

func mapPDUWriteError(err error) error {
	switch {
	case err == nil:
		return nil
	case db.IsUniqueViolation(err):
		return httpx.Conflict("A PDU with this name already exists")
	case db.IsForeignKeyViolation(err):
		return httpx.FieldError("location_id", "is not a known location")
	}
	return err
}

// deletePDU removes a PDU that feeds no server any more.
func deletePDU(ctx context.Context, q db.Querier, id string) error {
	tag, err := q.Exec(ctx, `DELETE FROM energy_pdus WHERE id = $1`, id)
	if db.IsForeignKeyViolation(err) {
		return httpx.Conflict("This PDU still feeds servers: remove its outlets from their energy sources first")
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errPDUNotFound()
	}
	return nil
}

// listPDUOutlets returns the mapped outlets of the given PDUs (all when nil),
// by PDU, ordered by outlet.
func listPDUOutlets(ctx context.Context, q db.Querier, pduIDs []string) (map[string][]PDUOutlet, error) {
	rows, err := q.Query(ctx, `
		SELECT o.pdu_id, o.outlet, a.id, a.kind, a.name, a.status
		  FROM energy_source_outlets o JOIN assets a ON a.id = o.asset_id
		 WHERE $1::uuid[] IS NULL OR o.pdu_id = ANY ($1)
		 ORDER BY o.pdu_id, o.outlet`, pduIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]PDUOutlet{}
	for rows.Next() {
		var pduID string
		var o PDUOutlet
		if err := rows.Scan(&pduID, &o.Outlet, &o.Asset.ID, &o.Asset.Kind, &o.Asset.Name, &o.Asset.Status); err != nil {
			return nil, err
		}
		out[pduID] = append(out[pduID], o)
	}
	return out, rows.Err()
}

// locationRef builds the {id, name} of an optional location.
func locationRef(id, name *string) *apitypes.NamedRef {
	if id == nil {
		return nil
	}
	ref := &apitypes.NamedRef{ID: *id}
	if name != nil {
		ref.Name = *name
	}
	return ref
}
