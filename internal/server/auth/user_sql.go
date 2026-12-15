package auth

import (
	"github.com/jackc/pgx/v5"
)

// UserSelect selects every column read by ScanUser (users aliased "u", roles
// aliased "r"). Callers append WHERE / ORDER BY / LIMIT clauses. It is shared
// with the users module, which co-owns the users table.
const UserSelect = `SELECT u.id, u.email, u.username, u.display_name,
       r.id, r.name, r.permissions,
       u.is_active, u.totp_enabled, u.locale, u.must_change_password,
       u.last_login_at, u.created_at, u.updated_at
  FROM users u
  JOIN roles r ON r.id = u.role_id`

// ScanUser scans one row produced by UserSelect. Timestamps are normalised to
// UTC so the JSON encoding is RFC 3339 UTC.
func ScanUser(row pgx.Row) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Email, &u.Username, &u.DisplayName,
		&u.Role.ID, &u.Role.Name, &u.RolePermissions,
		&u.IsActive, &u.TOTPEnabled, &u.Locale, &u.MustChangePassword,
		&u.LastLoginAt, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return User{}, err
	}
	if u.RolePermissions == nil {
		u.RolePermissions = []string{}
	}
	if u.LastLoginAt != nil {
		t := u.LastLoginAt.UTC()
		u.LastLoginAt = &t
	}
	u.CreatedAt = u.CreatedAt.UTC()
	u.UpdatedAt = u.UpdatedAt.UTC()
	return u, nil
}
