package auth

import (
	"context"
	"time"

	"github.com/infradash/infradash/internal/server/db"
)

func (r *repository) lookupAPIToken(ctx context.Context, tokenHash []byte) (*tokenRecord, error) {
	var t tokenRecord
	err := r.db.QueryRow(ctx, `
		SELECT t.id, t.kind, t.permissions, t.expires_at, t.revoked_at, t.last_used_at,
		       u.id, u.username, u.display_name, u.is_active, u.totp_enabled,
		       r.name, r.permissions
		  FROM api_tokens t
		  JOIN users u ON u.id = t.user_id
		  JOIN roles r ON r.id = u.role_id
		 WHERE t.token_hash = $1`, tokenHash).Scan(
		&t.ID, &t.Kind, &t.Permissions, &t.ExpiresAt, &t.RevokedAt, &t.LastUsedAt,
		&t.Owner.UserID, &t.Owner.Username, &t.Owner.DisplayName, &t.Owner.IsActive, &t.Owner.TOTPEnabled,
		&t.Owner.RoleName, &t.Owner.RolePermissions)
	if err != nil {
		if db.IsNoRows(err) {
			return nil, errNotFound
		}
		return nil, err
	}
	return &t, nil
}

func (r *repository) touchAPIToken(ctx context.Context, tokenID, ip string, at time.Time) error {
	_, err := r.db.Exec(ctx, `
		UPDATE api_tokens
		   SET last_used_at = $2::timestamptz, last_used_ip = NULLIF($3::text, '')::inet
		 WHERE id = $1 AND (last_used_at IS NULL OR last_used_at < $2::timestamptz - interval '1 minute')`,
		tokenID, at, ip)
	return err
}
