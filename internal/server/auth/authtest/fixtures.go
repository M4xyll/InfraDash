package authtest

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/secrets"
)

// Default credentials of the admin created by Bootstrap.
const (
	AdminUsername = "admin"
	AdminEmail    = "admin@example.test"
	AdminPassword = "Correct-Horse-42!"
	SetupToken    = "setup-token-for-tests-0123456789"
)

// Bootstrap runs the first-run setup and returns a signed-in admin client.
func Bootstrap(t testing.TB, h http.Handler, svc *auth.Service) (*Client, *auth.Me) {
	t.Helper()
	svc.SetSetupToken(SetupToken)
	c := NewClient(t, h)
	res := c.Do(http.MethodPost, "/api/v1/setup", map[string]any{
		"setup_token": SetupToken, "email": AdminEmail, "username": AdminUsername,
		"display_name": "Admin", "password": AdminPassword, "instance_name": "Test Lab", "locale": "en",
	}).Expect(t, http.StatusCreated)
	var me auth.Me
	res.JSON(t, &me)
	c.UseMe(&me)
	return c, &me
}

// Login signs in without 2FA and returns the client and its Me.
func Login(t testing.TB, h http.Handler, login, password string) (*Client, *auth.Me) {
	t.Helper()
	c := NewClient(t, h)
	var out auth.LoginResponse
	c.Do(http.MethodPost, "/api/v1/auth/login", map[string]string{"login": login, "password": password}).
		Expect(t, http.StatusOK).JSON(t, &out)
	if out.MFARequired || out.Me == nil {
		t.Fatalf("login of %q unexpectedly requires MFA", login)
	}
	c.UseMe(out.Me)
	return c, out.Me
}

// RoleID returns the id of the role named name.
func RoleID(t testing.TB, pool *pgxpool.Pool, name string) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(), `SELECT id FROM roles WHERE lower(name) = lower($1)`, name).Scan(&id); err != nil {
		t.Fatalf("role %q: %v", name, err)
	}
	return id
}

// InsertAPIToken stores a token for userID directly and returns its secret.
func InsertAPIToken(t testing.TB, pool *pgxpool.Pool, userID, kind string, perms []string) string {
	t.Helper()
	secret, err := secrets.NewToken(auth.APITokenPrefix)
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	_, err = pool.Exec(context.Background(), `
		INSERT INTO api_tokens (user_id, name, kind, token_prefix, token_hash, permissions)
		VALUES ($1, 'test', $2, $3, $4, $5)`,
		userID, kind, secrets.TokenDisplayPrefix(secret), secrets.HashToken(secret), perms)
	if err != nil {
		t.Fatalf("insert token: %v", err)
	}
	return secret
}

// CountAudit counts audit entries with the given action and outcome.
func CountAudit(t testing.TB, pool *pgxpool.Pool, action string, success bool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM audit_logs WHERE action = $1 AND success = $2`, action, success).Scan(&n); err != nil {
		t.Fatalf("count audit: %v", err)
	}
	return n
}
