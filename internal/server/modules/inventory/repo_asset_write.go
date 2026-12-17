package inventory

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// lockAsset loads the stored fields of an asset FOR UPDATE; 404 when missing.
func lockAsset(ctx context.Context, tx pgx.Tx, id string) (assetState, error) {
	var (
		s     = assetState{ID: id}
		f     = &s.Fields
		attrs []byte
	)
	err := tx.QueryRow(ctx, `
		SELECT source, external_ref, kind, subtype, parent_id, location_id, name, hostname,
		       description, tags, provider, os, cpu_model, cpu_cores, memory_bytes, disk_bytes,
		       bandwidth_capacity_mbps, hypervisor, image, maintenance, monitoring, monthly_cost_cents,
		       currency, management_url, attributes
		  FROM assets WHERE id = $1 FOR UPDATE`, id).
		Scan(&s.Source, &s.ExternalRef, &f.Kind, &f.Subtype, &f.ParentID, &f.LocationID, &f.Name, &f.Hostname,
			&f.Description, &f.Tags, &f.Provider, &f.OS, &f.CPUModel, &f.CPUCores, &f.MemoryBytes, &f.DiskBytes,
			&f.BandwidthCapacityMbps, &f.Hypervisor, &f.Image, &f.Maintenance, &f.Monitoring, &f.MonthlyCostCents,
			&f.Currency, &f.ManagementURL, &attrs)
	if db.IsNoRows(err) {
		return s, errAssetNotFound()
	}
	if err != nil {
		return s, err
	}
	if f.Tags == nil {
		f.Tags = []string{}
	}
	f.Attributes = decodeAttributes(attrs)
	return s, nil
}

// encodeAttributes marshals attributes for the jsonb column (never null).
func encodeAttributes(attrs map[string]string) ([]byte, error) {
	if attrs == nil {
		attrs = map[string]string{}
	}
	return json.Marshal(attrs)
}

// insertAsset stores a new manual asset and returns its id.
func insertAsset(ctx context.Context, q db.Querier, f *assetFields) (string, error) {
	attrs, err := encodeAttributes(f.Attributes)
	if err != nil {
		return "", err
	}
	var id string
	err = q.QueryRow(ctx, `
		INSERT INTO assets (kind, subtype, parent_id, location_id, name, hostname, description, tags,
		                    provider, os, cpu_model, cpu_cores, memory_bytes, disk_bytes,
		                    bandwidth_capacity_mbps, hypervisor, image, source, maintenance, monitoring,
		                    monthly_cost_cents, currency, management_url, attributes)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17,
		        'manual', $18, $19, $20, $21, $22, $23)
		RETURNING id`,
		f.Kind, f.Subtype, f.ParentID, f.LocationID, f.Name, f.Hostname, f.Description, f.Tags,
		f.Provider, f.OS, f.CPUModel, f.CPUCores, f.MemoryBytes, f.DiskBytes,
		f.BandwidthCapacityMbps, f.Hypervisor, f.Image, f.Maintenance, f.Monitoring,
		f.MonthlyCostCents, f.Currency, f.ManagementURL, attrs).Scan(&id)
	return id, mapAssetError(err)
}

// updateAssetRow writes every editable field of an asset.
func updateAssetRow(ctx context.Context, q db.Querier, id string, f *assetFields) error {
	attrs, err := encodeAttributes(f.Attributes)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `
		UPDATE assets
		   SET subtype = $2, parent_id = $3, location_id = $4, name = $5, hostname = $6,
		       description = $7, tags = $8, provider = $9, os = $10, cpu_model = $11,
		       cpu_cores = $12, memory_bytes = $13, disk_bytes = $14, bandwidth_capacity_mbps = $15,
		       hypervisor = $16, image = $17, maintenance = $18, monitoring = $19, monthly_cost_cents = $20,
		       currency = $21, management_url = $22, attributes = $23, updated_at = now()
		 WHERE id = $1`,
		id, f.Subtype, f.ParentID, f.LocationID, f.Name, f.Hostname,
		f.Description, f.Tags, f.Provider, f.OS, f.CPUModel,
		f.CPUCores, f.MemoryBytes, f.DiskBytes, f.BandwidthCapacityMbps,
		f.Hypervisor, f.Image, f.Maintenance, f.Monitoring, f.MonthlyCostCents,
		f.Currency, f.ManagementURL, attrs)
	return mapAssetError(err)
}

// deleteAssetRow deletes an asset; children, agents, interfaces... cascade
// through foreign keys, and triggers release its assigned IP addresses and
// turn the agent-measured backup targets it backed into manually sized ones.
func deleteAssetRow(ctx context.Context, q db.Querier, id string) error {
	tag, err := q.Exec(ctx, `DELETE FROM assets WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errAssetNotFound()
	}
	return nil
}

// recordDiscoveryTombstone records that a discovered asset was deleted from
// the inventory UI, so discovery never re-creates it from a later report
// (containers and guests are keyed by their stable external_ref).
func recordDiscoveryTombstone(ctx context.Context, q db.Querier, ref, kind, name string) error {
	_, err := q.Exec(ctx, `
		INSERT INTO deleted_discovered_assets (external_ref, kind, name)
		VALUES ($1, $2, $3)
		ON CONFLICT (external_ref) DO UPDATE
		  SET kind = EXCLUDED.kind, name = EXCLUDED.name, deleted_at = now()`, ref, kind, name)
	return err
}

// mapAssetError turns constraint violations that escaped validation (races
// with a concurrent delete, schema checks) into client errors.
func mapAssetError(err error) error {
	switch {
	case err == nil:
		return nil
	case db.IsForeignKeyViolation(err):
		field := "parent_id"
		if db.ConstraintName(err) == "assets_location_id_fkey" {
			field = "location_id"
		}
		return httpx.FieldError(field, "does not exist").WithCause(err)
	case db.IsUniqueViolation(err):
		return httpx.Conflict("An asset with the same external reference already exists").WithCause(err)
	case db.IsCheckViolation(err):
		return (&httpx.Error{Status: http.StatusUnprocessableEntity, Code: httpx.CodeValidation,
			Message: "A value is out of the allowed range"}).WithCause(err)
	}
	return err
}
