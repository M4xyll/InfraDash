package auth

import (
	"context"
	"fmt"
	"time"

	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/secrets"
)

// Session tokens and CSRF tokens: 43 base62 characters (~256 bits).
const sessionTokenLen = 43

func (r *repository) lookupSession(ctx context.Context, tokenHash []byte) (*sessionRecord, error) {
	var s sessionRecord
	err := r.db.QueryRow(ctx, `
		SELECT s.id, s.csrf_token, s.mfa_pending, s.last_seen_at, s.expires_at,
		       u.id, u.username, u.display_name, u.is_active, u.totp_enabled,
		       r.name, r.permissions
		  FROM sessions s
		  JOIN users u ON u.id = s.user_id
		  JOIN roles r ON r.id = u.role_id
		 WHERE s.token_hash = $1`, tokenHash).Scan(
		&s.ID, &s.CSRFToken, &s.MFAPending, &s.LastSeenAt, &s.ExpiresAt,
		&s.Owner.UserID, &s.Owner.Username, &s.Owner.DisplayName, &s.Owner.IsActive, &s.Owner.TOTPEnabled,
		&s.Owner.RoleName, &s.Owner.RolePermissions)
	if err != nil {
		if db.IsNoRows(err) {
			return nil, errNotFound
		}
		return nil, err
	}
	return &s, nil
}

func (r *repository) touchSession(ctx context.Context, sessionID string, at time.Time) error {
	// The guard keeps concurrent requests from all writing the same row.
	_, err := r.db.Exec(ctx, `
		UPDATE sessions SET last_seen_at = $2::timestamptz
		 WHERE id = $1 AND last_seen_at < $2::timestamptz - interval '1 minute'`, sessionID, at)
	return err
}

// insertSession creates a session with fresh random token and CSRF token.
func insertSession(ctx context.Context, q db.Querier, ns newSession) (issuedSession, error) {
	token, err := secrets.RandomString(sessionTokenLen)
	if err != nil {
		return issuedSession{}, fmt.Errorf("auth: session token: %w", err)
	}
	csrf, err := secrets.RandomString(sessionTokenLen)
	if err != nil {
		return issuedSession{}, fmt.Errorf("auth: csrf token: %w", err)
	}
	var id string
	err = q.QueryRow(ctx, `
		INSERT INTO sessions (token_hash, user_id, csrf_token, mfa_pending, ip, user_agent, expires_at)
		VALUES ($1, $2, $3, $4, NULLIF($5::text, '')::inet, $6, $7)
		RETURNING id`,
		secrets.HashToken(token), ns.UserID, csrf, ns.MFAPending, ns.IP, ns.UserAgent, ns.ExpiresAt).Scan(&id)
	if err != nil {
		return issuedSession{}, err
	}
	return issuedSession{ID: id, Token: token, CSRFToken: csrf, ExpiresAt: ns.ExpiresAt.UTC()}, nil
}

// deleteSessionByHash removes the session identified by its token hash.
func deleteSessionByHash(ctx context.Context, q db.Querier, tokenHash []byte) error {
	_, err := q.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	return err
}

// deleteSessionByID removes one of userID's sessions; false when not found.
func (r *repository) deleteSessionByID(ctx context.Context, userID, sessionID string) (bool, error) {
	tag, err := r.db.Exec(ctx, `DELETE FROM sessions WHERE id = $1 AND user_id = $2`, sessionID, userID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// deleteUserSessions removes every session of userID except exceptID ("" = all).
func (r *repository) deleteUserSessions(ctx context.Context, userID, exceptID string) (int64, error) {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM sessions
		 WHERE user_id = $1 AND ($2::text = '' OR id::text <> $2::text)`, userID, exceptID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// listUserSessions returns the live, fully authenticated sessions of userID.
func (r *repository) listUserSessions(ctx context.Context, userID string, idle time.Duration) ([]Session, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, host(ip), user_agent, created_at, last_seen_at, expires_at
		  FROM sessions
		 WHERE user_id = $1 AND NOT mfa_pending
		   AND expires_at > now()
		   AND last_seen_at > now() - make_interval(secs => $2::double precision)
		 ORDER BY last_seen_at DESC
		 LIMIT 500`, userID, idle.Seconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		var s Session
		if err := rows.Scan(&s.ID, &s.IP, &s.UserAgent, &s.CreatedAt, &s.LastSeenAt, &s.ExpiresAt); err != nil {
			return nil, err
		}
		s.CreatedAt, s.LastSeenAt, s.ExpiresAt = s.CreatedAt.UTC(), s.LastSeenAt.UTC(), s.ExpiresAt.UTC()
		out = append(out, s)
	}
	return out, rows.Err()
}

// deleteExpiredSessions purges sessions past their absolute or idle expiry.
func (r *repository) deleteExpiredSessions(ctx context.Context, idle time.Duration) (int64, error) {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM sessions
		 WHERE expires_at <= now()
		    OR last_seen_at <= now() - make_interval(secs => $1::double precision)`, idle.Seconds())
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
