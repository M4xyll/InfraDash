package users

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

const tokenSelect = `
	SELECT t.id, t.name, t.kind, t.token_prefix, t.permissions, u.id, u.username,
	       t.expires_at, t.last_used_at, host(t.last_used_ip), t.revoked_at, t.created_at
	  FROM api_tokens t
	  JOIN users u ON u.id = t.user_id`

// maxListedTokens bounds GET /tokens (the endpoint is not paginated).
const maxListedTokens = 1000

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func scanToken(row pgx.Row) (APIToken, error) {
	var t APIToken
	err := row.Scan(&t.ID, &t.Name, &t.Kind, &t.TokenPrefix, &t.Permissions, &t.User.ID, &t.User.Username,
		&t.ExpiresAt, &t.LastUsedAt, &t.LastUsedIP, &t.RevokedAt, &t.CreatedAt)
	if err != nil {
		return APIToken{}, err
	}
	if t.Permissions == nil {
		t.Permissions = []string{}
	}
	t.ExpiresAt, t.LastUsedAt, t.RevokedAt = utcPtr(t.ExpiresAt), utcPtr(t.LastUsedAt), utcPtr(t.RevokedAt)
	t.CreatedAt = t.CreatedAt.UTC()
	return t, nil
}

func (r *repository) listTokens(ctx context.Context, userID string) ([]APIToken, error) {
	rows, err := r.db.Query(ctx, tokenSelect+` WHERE t.user_id = $1 ORDER BY t.created_at DESC, t.id LIMIT $2`,
		userID, maxListedTokens)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []APIToken{}
	for rows.Next() {
		t, err := scanToken(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func getToken(ctx context.Context, q db.Querier, id string) (APIToken, error) {
	t, err := scanToken(q.QueryRow(ctx, tokenSelect+` WHERE t.id = $1`, id))
	if db.IsNoRows(err) {
		return APIToken{}, httpx.NotFound("Token")
	}
	return t, err
}

// newTokenRow is a token to insert; Hash is SHA-256 of the secret.
type newTokenRow struct {
	UserID      string
	Name        string
	Kind        string
	Prefix      string
	Hash        []byte
	Permissions []string
	ExpiresAt   *time.Time
}

func (r *repository) insertToken(ctx context.Context, t newTokenRow) (string, error) {
	var id string
	err := r.db.QueryRow(ctx, `
		INSERT INTO api_tokens (user_id, name, kind, token_prefix, token_hash, permissions, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id`,
		t.UserID, t.Name, t.Kind, t.Prefix, t.Hash, t.Permissions, t.ExpiresAt).Scan(&id)
	return id, err
}

// revokeToken marks a token revoked; false when it already was.
func (r *repository) revokeToken(ctx context.Context, id string) (bool, error) {
	tag, err := r.db.Exec(ctx, `UPDATE api_tokens SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}
