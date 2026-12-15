package users

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

const roleSelect = `
	SELECT r.id, r.name, r.description, r.permissions, r.is_system,
	       (SELECT count(*) FROM users u WHERE u.role_id = r.id)::int,
	       r.created_at, r.updated_at
	  FROM roles r`

func scanRole(row pgx.Row) (Role, error) {
	var x Role
	err := row.Scan(&x.ID, &x.Name, &x.Description, &x.Permissions, &x.IsSystem, &x.UserCount,
		&x.CreatedAt, &x.UpdatedAt)
	if err != nil {
		return Role{}, err
	}
	if x.Permissions == nil {
		x.Permissions = []string{}
	}
	x.CreatedAt, x.UpdatedAt = x.CreatedAt.UTC(), x.UpdatedAt.UTC()
	return x, nil
}

func (r *repository) listRoles(ctx context.Context) ([]Role, error) {
	rows, err := r.db.Query(ctx, roleSelect+` ORDER BY r.is_system DESC, lower(r.name)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Role{}
	for rows.Next() {
		x, err := scanRole(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// getRole loads a role; notFound is returned when missing so callers can
// choose between a 404 and a field error.
func getRole(ctx context.Context, q db.Querier, id string, notFound error) (Role, error) {
	x, err := scanRole(q.QueryRow(ctx, roleSelect+` WHERE r.id = $1`, id))
	if db.IsNoRows(err) {
		return Role{}, notFound
	}
	return x, err
}

func errRoleNotFound() error { return httpx.NotFound("Role") }

func insertRole(ctx context.Context, q db.Querier, name, description string, perms []string) (string, error) {
	var id string
	err := q.QueryRow(ctx, `
		INSERT INTO roles (name, description, permissions) VALUES ($1, $2, $3)
		RETURNING id`, name, description, perms).Scan(&id)
	return id, err
}

// updateRole applies a partial update (nil = unchanged).
func updateRole(ctx context.Context, q db.Querier, id string, name, description *string, perms []string) error {
	var permsArg any
	if perms != nil {
		permsArg = perms
	}
	_, err := q.Exec(ctx, `
		UPDATE roles SET name = COALESCE($2, name),
		       description = COALESCE($3, description),
		       permissions = COALESCE($4::text[], permissions),
		       updated_at = now()
		 WHERE id = $1`, id, name, description, permsArg)
	return err
}

func deleteRole(ctx context.Context, q db.Querier, id string) error {
	_, err := q.Exec(ctx, `DELETE FROM roles WHERE id = $1`, id)
	return err
}
