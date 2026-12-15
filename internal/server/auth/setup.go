package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/httpx"
)

// setupLockKey is the transaction-level advisory lock serialising concurrent
// POST /setup requests (two racing requests must not both create an admin).
const setupLockKey int64 = 0x1D_A5_5E_70

// maxInstanceNameLength mirrors the instance.name setting definition.
const maxInstanceNameLength = 64

var errSetupCompleted = errors.New("auth: setup already completed")

// errSetupDone is the 409 answered once a user exists.
func errSetupDone() *httpx.Error {
	return httpx.NewError(http.StatusConflict, httpx.CodeSetupCompleted, "Setup has already been completed")
}

// setupRequest is the body of POST /setup.
type setupRequest struct {
	SetupToken   string `json:"setup_token"`
	Email        string `json:"email"`
	Username     string `json:"username"`
	DisplayName  string `json:"display_name"`
	Password     string `json:"password"`
	InstanceName string `json:"instance_name"`
	Locale       string `json:"locale"`
}

func (in *setupRequest) normalize() {
	in.Email = NormalizeEmail(in.Email)
	in.Username = strings.TrimSpace(in.Username)
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	in.InstanceName = strings.TrimSpace(in.InstanceName)
	in.Locale = strings.TrimSpace(in.Locale)
}

func (in *setupRequest) validate() error {
	v := httpx.NewValidator()
	ValidateEmail(v, "email", in.Email)
	ValidateUsername(v, "username", in.Username)
	ValidateDisplayName(v, "display_name", in.DisplayName)
	if err := CheckPasswordPolicy(in.Password, in.Username, in.Email); err != nil {
		v.Add("password", err.Error())
	}
	v.Required("instance_name", in.InstanceName)
	v.MaxLen("instance_name", in.InstanceName, maxInstanceNameLength)
	v.NoControlChars("instance_name", in.InstanceName, false)
	ValidateLocale(v, "locale", in.Locale)
	return v.Err()
}

// createInitialAdmin creates the first user with the system 'admin' role and
// opens their session, atomically. errSetupCompleted is returned when a user
// already exists (including one created by a concurrent request).
func (s *Service) createInitialAdmin(ctx context.Context, r *http.Request, in *setupRequest, hash string) (string, issuedSession, error) {
	var userID string
	var sess issuedSession
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, setupLockKey); err != nil {
			return err
		}
		exists, err := anyUserExists(ctx, tx)
		if err != nil {
			return err
		}
		if exists {
			return errSetupCompleted
		}
		var roleID string
		if err := tx.QueryRow(ctx,
			`SELECT id FROM roles WHERE lower(name) = 'admin' AND is_system`).Scan(&roleID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO users (email, username, display_name, password_hash, role_id, locale, last_login_at)
			VALUES ($1, $2, $3, $4, $5, $6, now())
			RETURNING id`,
			in.Email, in.Username, in.DisplayName, hash, roleID, in.Locale).Scan(&userID); err != nil {
			return err
		}
		sess, err = insertSession(ctx, tx, s.newSessionFor(r, userID, false))
		return err
	})
	return userID, sess, err
}
