package inventory

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

// locationSelect selects every column read by scanLocation. asset_count
// includes VMs and containers: they carry their root server's location.
const locationSelect = `SELECT l.id, l.name, l.kind, l.provider, l.address, l.city, l.country_code, l.notes,
       (SELECT count(*) FROM assets x WHERE x.location_id = l.id),
       l.created_at, l.updated_at
  FROM locations l`

func scanLocation(row pgx.Row) (Location, error) {
	var l Location
	err := row.Scan(&l.ID, &l.Name, &l.Kind, &l.Provider, &l.Address, &l.City, &l.CountryCode, &l.Notes,
		&l.AssetCount, &l.CreatedAt, &l.UpdatedAt)
	if err != nil {
		return Location{}, err
	}
	l.CreatedAt, l.UpdatedAt = l.CreatedAt.UTC(), l.UpdatedAt.UTC()
	return l, nil
}

func errLocationNotFound() *httpx.Error { return httpx.NotFound("Location") }

// likePattern escapes LIKE metacharacters and wraps q in wildcards.
func likePattern(q string) string { return "%" + escapeLike(q) + "%" }

// prefixPattern escapes LIKE metacharacters and appends a trailing wildcard.
func prefixPattern(q string) string { return escapeLike(q) + "%" }

func escapeLike(q string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
}

// listLocations serves GET /locations (q matches name, city and provider).
func listLocations(ctx context.Context, q db.Querier, search string, page httpx.Page) ([]Location, int, error) {
	where := ""
	var args []any
	if search != "" {
		args = append(args, likePattern(search))
		where = ` WHERE (l.name ILIKE $1 OR l.city ILIKE $1 OR l.provider ILIKE $1)`
	}
	var total int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM locations l`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, page.Limit, page.Offset)
	sql := fmt.Sprintf(`%s%s ORDER BY lower(l.name), l.id LIMIT $%d OFFSET $%d`,
		locationSelect, where, len(args)-1, len(args))
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Location{}
	for rows.Next() {
		l, err := scanLocation(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, l)
	}
	return out, total, rows.Err()
}

// allLocations returns every location ordered by name (tree view).
func allLocations(ctx context.Context, q db.Querier) ([]Location, error) {
	rows, err := q.Query(ctx, locationSelect+` ORDER BY lower(l.name), l.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Location{}
	for rows.Next() {
		l, err := scanLocation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// getLocation loads a location; 404 when missing.
func getLocation(ctx context.Context, q db.Querier, id string) (Location, error) {
	l, err := scanLocation(q.QueryRow(ctx, locationSelect+` WHERE l.id = $1`, id))
	if db.IsNoRows(err) {
		return Location{}, errLocationNotFound()
	}
	return l, err
}

// lockLocation loads the editable fields of a location FOR UPDATE.
func lockLocation(ctx context.Context, tx pgx.Tx, id string) (locationFields, error) {
	var f locationFields
	err := tx.QueryRow(ctx, `
		SELECT name, kind, provider, address, city, country_code, notes
		  FROM locations WHERE id = $1 FOR UPDATE`, id).
		Scan(&f.Name, &f.Kind, &f.Provider, &f.Address, &f.City, &f.CountryCode, &f.Notes)
	if db.IsNoRows(err) {
		return f, errLocationNotFound()
	}
	return f, err
}

// locationExists reports whether a location row exists.
func locationExists(ctx context.Context, q db.Querier, id string) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM locations WHERE id = $1)`, id).Scan(&ok)
	return ok, err
}

func insertLocation(ctx context.Context, q db.Querier, f locationFields) (string, error) {
	var id string
	err := q.QueryRow(ctx, `
		INSERT INTO locations (name, kind, provider, address, city, country_code, notes)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id`,
		f.Name, f.Kind, f.Provider, f.Address, f.City, f.CountryCode, f.Notes).Scan(&id)
	return id, mapLocationError(err)
}

func updateLocation(ctx context.Context, q db.Querier, id string, f locationFields) error {
	_, err := q.Exec(ctx, `
		UPDATE locations
		   SET name = $2, kind = $3, provider = $4, address = $5, city = $6,
		       country_code = $7, notes = $8, updated_at = now()
		 WHERE id = $1`,
		id, f.Name, f.Kind, f.Provider, f.Address, f.City, f.CountryCode, f.Notes)
	return mapLocationError(err)
}

// locationAssets lists the assets placed in a location (events on delete,
// where the foreign key clears their location_id).
func locationAssets(ctx context.Context, q db.Querier, id string) ([]assetKey, error) {
	return queryAssetKeys(ctx, q, `SELECT id, kind FROM assets WHERE location_id = $1`, id)
}

func deleteLocation(ctx context.Context, q db.Querier, id string) error {
	tag, err := q.Exec(ctx, `DELETE FROM locations WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errLocationNotFound()
	}
	return nil
}

// mapLocationError turns constraint violations into client errors.
func mapLocationError(err error) error {
	switch {
	case err == nil:
		return nil
	case db.IsUniqueViolation(err):
		return httpx.Conflict("A location with this name already exists").WithCause(err)
	case db.IsCheckViolation(err):
		return httpx.Validation(map[string]string{"location": "has an invalid value"}).WithCause(err)
	}
	return err
}
