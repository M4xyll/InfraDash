package auth_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/auth/authtest"
)

func TestLoginLogoutAndCSRF(t *testing.T) {
	h := newHarness(t)
	h.bootstrap()

	c := h.client()
	res := login(c, "ADMIN@example.test", "wrong-password-123")
	if res.Status != 401 || res.ErrorCode() != "unauthorized" {
		t.Fatalf("bad password: %d %s", res.Status, res.Body)
	}
	unknown := login(c, "ghost", "wrong-password-123")
	if unknown.Status != 401 || string(unknown.Body) != string(res.Body) {
		t.Fatalf("unknown user must get the same answer: %s vs %s", unknown.Body, res.Body)
	}

	var out auth.LoginResponse
	login(c, authtest.AdminUsername, authtest.AdminPassword).Expect(t, 200).JSON(t, &out)
	if out.MFARequired || out.Me == nil || out.Me.CSRFToken == "" {
		t.Fatalf("login response %+v", out)
	}
	sessionCookie := c.Cookie

	// Unsafe method without CSRF header is refused; with it, accepted.
	if res := c.Do(http.MethodPatch, "/api/v1/auth/me", map[string]string{"display_name": "Boss"}); res.Status != 403 {
		t.Fatalf("PATCH without CSRF: %d", res.Status)
	}
	c.CSRF = out.Me.CSRFToken
	var me auth.Me
	c.Do(http.MethodPatch, "/api/v1/auth/me", map[string]string{"display_name": "Boss", "locale": "fr"}).
		Expect(t, 200).JSON(t, &me)
	if me.User.DisplayName != "Boss" || me.User.Locale != "fr" {
		t.Fatalf("profile not updated: %+v", me.User)
	}
	if res := c.Do(http.MethodPatch, "/api/v1/auth/me", map[string]string{"locale": "de"}); res.Status != 422 {
		t.Fatalf("invalid locale: %d", res.Status)
	}

	// Logging in again rotates the session: the previous token is dead.
	login(c, authtest.AdminEmail, authtest.AdminPassword).Expect(t, 200)
	if c.Cookie == sessionCookie {
		t.Fatal("session token not rotated on login")
	}
	old := authtest.NewClient(t, h.h)
	old.Cookie = sessionCookie
	old.Do(http.MethodGet, "/api/v1/auth/me", nil).Expect(t, 401)

	c.CSRF = ""
	c.Do(http.MethodPost, "/api/v1/auth/logout", nil).Expect(t, 403) // CSRF applies to logout too
	var fresh auth.Me
	c.Do(http.MethodGet, "/api/v1/auth/me", nil).Expect(t, 200).JSON(t, &fresh)
	c.CSRF = fresh.CSRFToken
	kept := c.Cookie
	c.Do(http.MethodPost, "/api/v1/auth/logout", nil).Expect(t, 204)
	if c.Cookie != "" {
		t.Fatal("logout must clear the cookie")
	}
	c.Cookie = kept
	c.Do(http.MethodGet, "/api/v1/auth/me", nil).Expect(t, 401)

	if authtest.CountAudit(t, h.pool, "auth.login", false) != 2 || authtest.CountAudit(t, h.pool, "auth.logout", true) != 1 {
		t.Fatal("login/logout audit entries missing")
	}
	var reasons []string
	rows, err := h.pool.Query(context.Background(),
		`SELECT metadata->>'reason' FROM audit_logs WHERE action = 'auth.login' AND NOT success ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var r string
		_ = rows.Scan(&r)
		reasons = append(reasons, r)
	}
	if len(reasons) != 2 || reasons[0] != "bad_password" || reasons[1] != "unknown_user" {
		t.Fatalf("audit reasons %v", reasons)
	}
}

func TestLoginLockout(t *testing.T) {
	h := newHarness(t)
	h.bootstrap()
	c := h.client()
	for i := 0; i < 5; i++ {
		c.IP = "203.0.113." + string(rune('1'+i)) // stay below the per-IP limit
		login(c, authtest.AdminUsername, "not-the-password-1").Expect(t, 401)
	}
	var until *time.Time
	var failures int
	h.scalar(&failures, `SELECT failed_login_count FROM users WHERE username = $1`, authtest.AdminUsername)
	h.scalar(&until, `SELECT locked_until FROM users WHERE username = $1`, authtest.AdminUsername)
	if failures != 5 || until == nil || time.Until(*until) < 14*time.Minute || time.Until(*until) > 16*time.Minute {
		t.Fatalf("lock not applied: failures=%d until=%v", failures, until)
	}
	// Even the right password is refused while locked, with the generic error.
	c.IP = "203.0.113.50"
	if res := login(c, authtest.AdminUsername, authtest.AdminPassword); res.Status != 401 {
		t.Fatalf("locked account accepted the password: %d", res.Status)
	}
	var reason string
	h.scalar(&reason, `SELECT metadata->>'reason' FROM audit_logs WHERE action = 'auth.login' ORDER BY id DESC LIMIT 1`)
	if reason != "locked" {
		t.Fatalf("audit reason %q", reason)
	}

	// Once the lock expires a successful login resets the counter.
	h.exec(`UPDATE users SET locked_until = now() - interval '1 second' WHERE username = $1`, authtest.AdminUsername)
	login(c, authtest.AdminUsername, authtest.AdminPassword).Expect(t, 200)
	h.scalar(&failures, `SELECT failed_login_count FROM users WHERE username = $1`, authtest.AdminUsername)
	if failures != 0 {
		t.Fatalf("counter not reset: %d", failures)
	}

	// Inactive accounts cannot sign in (generic answer, real reason audited).
	h.exec(`UPDATE users SET is_active = false WHERE username = $1`, authtest.AdminUsername)
	login(c, authtest.AdminUsername, authtest.AdminPassword).Expect(t, 401)
	h.scalar(&reason, `SELECT metadata->>'reason' FROM audit_logs WHERE action = 'auth.login' ORDER BY id DESC LIMIT 1`)
	if reason != "inactive" {
		t.Fatalf("audit reason %q", reason)
	}
}

func TestLoginRateLimitPerIP(t *testing.T) {
	h := newHarness(t)
	c := h.client()
	c.IP = "198.51.100.77"
	for i := 0; i < 10; i++ {
		login(c, "nobody", "irrelevant-password").Expect(t, 401)
	}
	res := login(c, "nobody", "irrelevant-password")
	if res.Status != 429 || res.Header.Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After, got %d", res.Status)
	}
	other := h.client()
	other.IP = "198.51.100.78"
	login(other, "nobody", "irrelevant-password").Expect(t, 401)
}

func TestPasswordChangeRevokesOtherSessions(t *testing.T) {
	h := newHarness(t)
	admin, _ := h.bootstrap()
	other, _ := authtest.Login(t, h.h, authtest.AdminUsername, authtest.AdminPassword)

	res := admin.Do(http.MethodPost, "/api/v1/auth/password", map[string]string{
		"current_password": "wrong-current-pass", "new_password": "Brand-New-Secret-77"})
	if res.Status != 422 {
		t.Fatalf("wrong current password: %d %s", res.Status, res.Body)
	}
	res = admin.Do(http.MethodPost, "/api/v1/auth/password", map[string]string{
		"current_password": authtest.AdminPassword, "new_password": authtest.AdminUsername})
	if res.Status != 422 {
		t.Fatalf("policy not enforced: %d", res.Status)
	}
	h.exec(`UPDATE users SET must_change_password = true`)
	admin.Do(http.MethodPost, "/api/v1/auth/password", map[string]string{
		"current_password": authtest.AdminPassword, "new_password": "Brand-New-Secret-77"}).Expect(t, 204)

	admin.Do(http.MethodGet, "/api/v1/auth/me", nil).Expect(t, 200)
	other.Do(http.MethodGet, "/api/v1/auth/me", nil).Expect(t, 401)
	var must bool
	h.scalar(&must, `SELECT must_change_password FROM users`)
	if must {
		t.Fatal("must_change_password not cleared")
	}
	login(h.client(), authtest.AdminUsername, authtest.AdminPassword).Expect(t, 401)
	login(h.client(), authtest.AdminUsername, "Brand-New-Secret-77").Expect(t, 200)
	if authtest.CountAudit(t, h.pool, "auth.password_changed", true) != 1 {
		t.Fatal("password change not audited")
	}
}

func TestAPITokenPrincipal(t *testing.T) {
	h := newHarness(t)
	_, me := h.bootstrap()
	secret := authtest.InsertAPIToken(t, h.pool, me.User.ID, auth.TokenKindAPI, []string{"assets:read"})

	c := h.client()
	c.Bearer = secret
	res := c.Do(http.MethodGet, "/api/v1/auth/me", nil).Expect(t, 200)
	assertMeShape(t, res.Body)
	var tm auth.Me
	res.JSON(t, &tm)
	if tm.AuthMethod != "api_token" || tm.CSRFToken != "" || tm.SessionExpiresAt != nil ||
		len(tm.Permissions) != 1 || tm.Permissions[0] != "assets:read" {
		t.Fatalf("token Me %+v", tm)
	}
	// Tokens never need CSRF, but cannot manage credentials.
	if res := c.Do(http.MethodPatch, "/api/v1/auth/me", map[string]string{"display_name": "x"}); res.Status != 403 {
		t.Fatalf("token changed the profile: %d", res.Status)
	}
	var used *time.Time
	h.scalar(&used, `SELECT last_used_at FROM api_tokens`)
	if used == nil {
		t.Fatal("last_used_at not recorded")
	}
	h.exec(`UPDATE api_tokens SET revoked_at = now()`)
	c.Do(http.MethodGet, "/api/v1/auth/me", nil).Expect(t, 401)
}

func TestMandatory2FAGating(t *testing.T) {
	h := newHarness(t)
	admin, _ := h.bootstrap()
	if err := h.deps.Settings.Set(context.Background(), "security.require_2fa", true); err != nil {
		t.Fatal(err)
	}
	var me auth.Me
	admin.Do(http.MethodGet, "/api/v1/auth/me", nil).Expect(t, 200).JSON(t, &me)
	if !me.MustSetup2FA {
		t.Fatal("must_setup_2fa not set")
	}
	res := admin.Do(http.MethodGet, authtest.ProbePath, nil)
	if res.Status != 403 || res.ErrorCode() != "mfa_required" {
		t.Fatalf("probe: %d %s", res.Status, res.Body)
	}
	admin.Do(http.MethodGet, "/api/v1/auth/sessions", nil).Expect(t, 200)

	enrolTOTP(t, admin)
	admin.Do(http.MethodGet, authtest.ProbePath, nil).Expect(t, 204)
}
