package users

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

// repository holds the SQL of the users module (users, roles, api_tokens).
type repository struct {
	db *pgxpool.Pool
}

// adminGuardLockKey serialises every change that may remove an active
// administrator, so two concurrent demotions cannot both pass the
// "another admin remains" check.
const adminGuardLockKey int64 = 0x1D_A5_AD_31

func lockAdminGuard(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, adminGuardLockKey)
	return err
}

// userFilter holds the GET /users query.
type userFilter struct {
	Q        string
	RoleID   string
	IsActive *bool
	Sort     string
	Page     httpx.Page
}

// userSorts is the ORDER BY allow-list.
var userSorts = map[string]string{
	"":               "lower(u.username)",
	"username":       "lower(u.username)",
	"-username":      "lower(u.username) DESC",
	"email":          "u.email",
	"-email":         "u.email DESC",
	"display_name":   "lower(u.display_name)",
	"-display_name":  "lower(u.display_name) DESC",
	"created_at":     "u.created_at",
	"-created_at":    "u.created_at DESC",
	"last_login_at":  "u.last_login_at ASC NULLS FIRST",
	"-last_login_at": "u.last_login_at DESC NULLS LAST",
}

// buildUserWhere returns the WHERE clause and its positional arguments.
func buildUserWhere(f userFilter) (string, []any) {
	var conds []string
	var args []any
	add := func(format string, arg any) {
		args = append(args, arg)
		conds = append(conds, fmt.Sprintf(format, len(args)))
	}
	if f.Q != "" {
		add(`(u.username ILIKE $%[1]d OR u.email ILIKE $%[1]d OR u.display_name ILIKE $%[1]d)`, likePattern(f.Q))
	}
	if f.RoleID != "" {
		add(`u.role_id = $%d`, f.RoleID)
	}
	if f.IsActive != nil {
		add(`u.is_active = $%d`, *f.IsActive)
	}
	if len(conds) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

// likePattern escapes LIKE metacharacters and wraps q in wildcards.
func likePattern(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(q) + "%"
}

func (r *repository) listUsers(ctx context.Context, f userFilter) ([]User, int, error) {
	where, args := buildUserWhere(f)
	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM users u`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	order, ok := userSorts[f.Sort]
	if !ok {
		order = userSorts[""]
	}
	args = append(args, f.Page.Limit, f.Page.Offset)
	query := fmt.Sprintf(`%s%s ORDER BY %s, u.id LIMIT $%d OFFSET $%d`,
		auth.UserSelect, where, order, len(args)-1, len(args))
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := auth.ScanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, u)
	}
	return out, total, rows.Err()
}

// getUser loads a user; 404 when missing.
func getUser(ctx context.Context, q db.Querier, id string) (User, error) {
	u, err := auth.ScanUser(q.QueryRow(ctx, auth.UserSelect+` WHERE u.id = $1`, id))
	if db.IsNoRows(err) {
		return User{}, httpx.NotFound("User")
	}
	return u, err
}

func insertUser(ctx context.Context, q db.Querier, in *createUserRequest, hash string) (string, error) {
	var id string
	err := q.QueryRow(ctx, `
		INSERT INTO users (email, username, display_name, password_hash, role_id, must_change_password)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id`,
		in.Email, in.Username, in.DisplayName, hash, in.RoleID, in.MustChangePassword).Scan(&id)
	return id, err
}

// updateUser applies a partial update (nil fields unchanged).
func updateUser(ctx context.Context, q db.Querier, id string, in *updateUserRequest) error {
	roleID := ""
	if in.RoleID != nil {
		roleID = *in.RoleID
	}
	_, err := q.Exec(ctx, `
		UPDATE users SET
		       email        = COALESCE($2, email),
		       username     = COALESCE($3, username),
		       display_name = COALESCE($4, display_name),
		       role_id      = COALESCE(NULLIF($5::text, '')::uuid, role_id),
		       is_active    = COALESCE($6, is_active),
		       locale       = COALESCE($7, locale),
		       updated_at   = now()
		 WHERE id = $1`,
		id, in.Email, in.Username, in.DisplayName, roleID, in.IsActive, in.Locale)
	return err
}

func deleteUser(ctx context.Context, q db.Querier, id string) error {
	_, err := q.Exec(ctx, `DELETE FROM users WHERE id = $1`, id)
	return err
}

// countOtherActiveAdmins counts active administrators other than userID.
func countOtherActiveAdmins(ctx context.Context, q db.Querier, userID string) (int, error) {
	var n int
	err := q.QueryRow(ctx, `
		SELECT count(*) FROM users u JOIN roles r ON r.id = u.role_id
		 WHERE u.is_active AND '*' = ANY(r.permissions) AND u.id <> $1`, userID).Scan(&n)
	return n, err
}

// countActiveAdminsOutsideRole counts active administrators whose role is
// not roleID.
func countActiveAdminsOutsideRole(ctx context.Context, q db.Querier, roleID string) (int, error) {
	var n int
	err := q.QueryRow(ctx, `
		SELECT count(*) FROM users u JOIN roles r ON r.id = u.role_id
		 WHERE u.is_active AND '*' = ANY(r.permissions) AND r.id <> $1`, roleID).Scan(&n)
	return n, err
}

// setPassword stores an administrator-chosen password and clears the
// account lockout.
func (r *repository) setPassword(ctx context.Context, id, hash string, mustChange bool) error {
	_, err := r.db.Exec(ctx, `
		UPDATE users SET password_hash = $2, must_change_password = $3, password_changed_at = now(),
		       failed_login_count = 0, locked_until = NULL, updated_at = now()
		 WHERE id = $1`, id, hash, mustChange)
	return err
}

// reset2FA removes the TOTP secret and recovery codes of a user.
func (r *repository) reset2FA(ctx context.Context, id string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE users SET totp_enabled = false, totp_secret_enc = NULL,
		       recovery_codes_hash = '{}', updated_at = now()
		 WHERE id = $1`, id)
	return err
}
