package views

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/db"
)

const layoutColumns = `id, name, is_default, positions, viewport, options, updated_at, created_at`

func scanLayout(row pgx.Row) (TopologyLayout, error) {
	var (
		l        TopologyLayout
		viewport []byte
	)
	if err := row.Scan(&l.ID, &l.Name, &l.IsDefault, &l.Positions, &viewport, &l.Options,
		&l.UpdatedAt, &l.CreatedAt); err != nil {
		return TopologyLayout{}, err
	}
	// The viewport is always written whole by this module; a partial legacy
	// value simply decodes to zeros.
	_ = json.Unmarshal(viewport, &l.Viewport)
	l.UpdatedAt, l.CreatedAt = l.UpdatedAt.UTC(), l.CreatedAt.UTC()
	return l, nil
}

// listLayouts returns every layout, the default one first.
func listLayouts(ctx context.Context, q db.Querier) ([]TopologyLayout, error) {
	rows, err := q.Query(ctx, `SELECT `+layoutColumns+` FROM topology_layouts
		ORDER BY is_default DESC, lower(name), id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (TopologyLayout, error) { return scanLayout(r) })
}

// getLayout returns a layout (pgx.ErrNoRows when absent).
func getLayout(ctx context.Context, q db.Querier, id string) (TopologyLayout, error) {
	return scanLayout(q.QueryRow(ctx, `SELECT `+layoutColumns+` FROM topology_layouts WHERE id = $1`, id))
}

// lockLayouts serialises layout writes so that the single-default invariant
// cannot race; reads are not blocked (SHARE ROW EXCLUSIVE conflicts with
// itself and with writers only).
func lockLayouts(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `LOCK TABLE topology_layouts IN SHARE ROW EXCLUSIVE MODE`)
	return err
}

// layoutExists reports whether a layout exists.
func layoutExists(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM topology_layouts WHERE id = $1)`, id).Scan(&exists)
	return exists, err
}

// clearDefault unsets the default flag of every layout except exceptID.
func clearDefault(ctx context.Context, tx pgx.Tx, exceptID string) error {
	_, err := tx.Exec(ctx, `UPDATE topology_layouts SET is_default = false, updated_at = now()
		WHERE is_default AND id::text <> $1`, exceptID)
	return err
}

// ensureDefault makes the most recently updated layout the default when no
// layout is (keeps "exactly one default" once layouts exist). avoidID is only
// chosen when it is the last layout left.
func ensureDefault(ctx context.Context, tx pgx.Tx, avoidID string) error {
	_, err := tx.Exec(ctx, `
		UPDATE topology_layouts SET is_default = true, updated_at = now()
		WHERE id = (SELECT id FROM topology_layouts ORDER BY (id::text = $1), updated_at DESC, id LIMIT 1)
		  AND NOT EXISTS (SELECT 1 FROM topology_layouts WHERE is_default)`, avoidID)
	return err
}

func insertLayout(ctx context.Context, tx pgx.Tx, in layoutInput, createdBy *string) (string, error) {
	viewport, err := json.Marshal(in.Viewport)
	if err != nil {
		return "", err
	}
	var id string
	err = tx.QueryRow(ctx, `
		INSERT INTO topology_layouts (name, is_default, positions, viewport, options, created_by)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		in.Name, in.IsDefault, in.Positions, viewport, in.Options, createdBy).Scan(&id)
	return id, err
}

func replaceLayout(ctx context.Context, tx pgx.Tx, id string, in layoutInput) error {
	viewport, err := json.Marshal(in.Viewport)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		UPDATE topology_layouts
		SET name = $2, is_default = $3, positions = $4, viewport = $5, options = $6, updated_at = now()
		WHERE id = $1`,
		id, in.Name, in.IsDefault, in.Positions, viewport, in.Options)
	return err
}

// deleteLayout deletes a layout and returns its name (pgx.ErrNoRows when absent).
func deleteLayout(ctx context.Context, tx pgx.Tx, id string) (string, error) {
	var name string
	err := tx.QueryRow(ctx, `DELETE FROM topology_layouts WHERE id = $1 RETURNING name`, id).Scan(&name)
	return name, err
}
