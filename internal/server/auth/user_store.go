package auth

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/db"
)

// repository holds the SQL of the auth package (users, sessions, api_tokens).
type repository struct {
	db *pgxpool.Pool
}

const credentialsSelect = `
	SELECT id, username, email, password_hash, is_active, totp_enabled, totp_secret_enc, locked_until
	  FROM users`

func scanCredentials(row pgx.Row) (*credentials, error) {
	var c credentials
	err := row.Scan(&c.UserID, &c.Username, &c.Email, &c.PasswordHash, &c.IsActive, &c.TOTPEnabled,
		&c.TOTPSecretEnc, &c.LockedUntil)
	if err != nil {
		if db.IsNoRows(err) {
			return nil, errNotFound
		}
		return nil, err
	}
	return &c, nil
}

// credentialsByLogin finds a user by email (when login contains "@", which
// usernames cannot) or by username, case-insensitively.
func (r *repository) credentialsByLogin(ctx context.Context, login string) (*credentials, error) {
	where := ` WHERE lower(username) = lower($1)`
	if strings.Contains(login, "@") {
		where = ` WHERE lower(email) = lower($1)`
	}
	return scanCredentials(r.db.QueryRow(ctx, credentialsSelect+where, login))
}

func (r *repository) credentialsByID(ctx context.Context, userID string) (*credentials, error) {
	return scanCredentials(r.db.QueryRow(ctx, credentialsSelect+` WHERE id = $1`, userID))
}

// userByID loads the API representation of a user.
func userByID(ctx context.Context, q db.Querier, userID string) (User, error) {
	u, err := ScanUser(q.QueryRow(ctx, UserSelect+` WHERE u.id = $1`, userID))
	if db.IsNoRows(err) {
		return User{}, errNotFound
	}
	return u, err
}

// recordLoginFailure increments the consecutive failure counter and applies
// the lockout schedule. The row lock taken by UPDATE serialises concurrent
// failures so every threshold crossing is seen exactly once.
func (r *repository) recordLoginFailure(ctx context.Context, userID string, now time.Time) (int, *time.Time, error) {
	var count int
	var until *time.Time
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			UPDATE users SET failed_login_count = failed_login_count + 1
			 WHERE id = $1 RETURNING failed_login_count`, userID).Scan(&count)
		if db.IsNoRows(err) {
			return nil // deleted concurrently: nothing to lock
		}
		if err != nil {
			return err
		}
		if d := lockDuration(count); d > 0 {
			t := now.Add(d).UTC()
			until = &t
			_, err := tx.Exec(ctx, `UPDATE users SET locked_until = $2 WHERE id = $1`, userID, t)
			return err
		}
		return nil
	})
	return count, until, err
}

// recordLoginSuccess resets the lockout state and stamps last_login_at.
func (r *repository) recordLoginSuccess(ctx context.Context, userID string, now time.Time) error {
	_, err := r.db.Exec(ctx, `
		UPDATE users SET failed_login_count = 0, locked_until = NULL, last_login_at = $2
		 WHERE id = $1`, userID, now)
	return err
}

// rehashPassword stores a new hash of the same password (parameter upgrade).
func (r *repository) rehashPassword(ctx context.Context, userID, hash string) error {
	_, err := r.db.Exec(ctx, `UPDATE users SET password_hash = $2 WHERE id = $1`, userID, hash)
	return err
}

// changePassword stores a new password chosen by the user.
func (r *repository) changePassword(ctx context.Context, userID, hash string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE users SET password_hash = $2, password_changed_at = now(),
		       must_change_password = false, updated_at = now()
		 WHERE id = $1`, userID, hash)
	return err
}

// updateProfile changes the caller-editable profile fields (nil = unchanged).
func (r *repository) updateProfile(ctx context.Context, userID string, displayName, locale *string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE users SET display_name = COALESCE($2, display_name),
		       locale = COALESCE($3, locale), updated_at = now()
		 WHERE id = $1`, userID, displayName, locale)
	return err
}

// setPendingTOTPSecret stores a not-yet-enabled TOTP secret; false when 2FA is
// already enabled.
func (r *repository) setPendingTOTPSecret(ctx context.Context, userID string, enc []byte) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE users SET totp_secret_enc = $2, updated_at = now()
		 WHERE id = $1 AND NOT totp_enabled`, userID, enc)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// enableTOTP turns on 2FA with the given recovery code hashes; false when 2FA
// is already enabled or no pending secret exists.
func (r *repository) enableTOTP(ctx context.Context, userID string, recoveryHashes [][]byte) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE users SET totp_enabled = true, recovery_codes_hash = $2, updated_at = now()
		 WHERE id = $1 AND NOT totp_enabled AND totp_secret_enc IS NOT NULL`, userID, recoveryHashes)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// disableTOTP removes the secret and recovery codes.
func (r *repository) disableTOTP(ctx context.Context, userID string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE users SET totp_enabled = false, totp_secret_enc = NULL,
		       recovery_codes_hash = '{}', updated_at = now()
		 WHERE id = $1`, userID)
	return err
}

// consumeRecoveryCode atomically removes a recovery code hash. ok is false when
// the code is unknown or was already used.
func (r *repository) consumeRecoveryCode(ctx context.Context, userID string, hash []byte) (remaining int, ok bool, err error) {
	err = r.db.QueryRow(ctx, `
		UPDATE users SET recovery_codes_hash = array_remove(recovery_codes_hash, $2::bytea)
		 WHERE id = $1 AND $2::bytea = ANY(recovery_codes_hash)
		RETURNING cardinality(recovery_codes_hash)`, userID, hash).Scan(&remaining)
	if db.IsNoRows(err) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return remaining, true, nil
}

// anyUserExists reports whether at least one user exists.
func anyUserExists(ctx context.Context, q db.Querier) (bool, error) {
	var exists bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users)`).Scan(&exists)
	return exists, err
}
