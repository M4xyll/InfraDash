package auth_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/core"
)

// enrolTOTP enables 2FA for the client's user and returns the secret and the
// recovery codes.
func enrolTOTP(t *testing.T, c *authtest.Client) (string, []string) {
	t.Helper()
	var setup auth.TOTPSetupResponse
	c.Do(http.MethodPost, "/api/v1/auth/2fa/setup", nil).Expect(t, 200).JSON(t, &setup)
	if setup.Secret == "" || setup.OTPAuthURL == "" {
		t.Fatalf("setup response %+v", setup)
	}
	if res := c.Do(http.MethodPost, "/api/v1/auth/2fa/enable", map[string]string{"code": "000000"}); res.Status != 422 {
		t.Fatalf("wrong enable code: %d", res.Status)
	}
	code, err := totp.GenerateCode(setup.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var rc auth.RecoveryCodesResponse
	c.Do(http.MethodPost, "/api/v1/auth/2fa/enable", map[string]string{"code": code}).Expect(t, 200).JSON(t, &rc)
	if len(rc.RecoveryCodes) != 10 {
		t.Fatalf("got %d recovery codes", len(rc.RecoveryCodes))
	}
	if res := c.Do(http.MethodPost, "/api/v1/auth/2fa/setup", nil); res.Status != 409 {
		t.Fatalf("setup while enabled: %d", res.Status)
	}
	return setup.Secret, rc.RecoveryCodes
}

func TestTwoFactorLoginFlow(t *testing.T) {
	h := newHarness(t)
	admin, _ := h.bootstrap()
	secret, recovery := enrolTOTP(t, admin)
	var enc []byte
	h.scalar(&enc, `SELECT totp_secret_enc FROM users`)
	if len(enc) == 0 || string(enc) == secret {
		t.Fatal("TOTP secret must be stored encrypted")
	}

	// Password step: pending session, no Me, nothing else reachable.
	c := h.client()
	var out auth.LoginResponse
	login(c, authtest.AdminUsername, authtest.AdminPassword).Expect(t, 200).JSON(t, &out)
	if !out.MFARequired || out.Me != nil || c.Cookie == "" {
		t.Fatalf("expected MFA step, got %+v", out)
	}
	pendingCookie := c.Cookie
	if res := c.Do(http.MethodGet, "/api/v1/auth/me", nil); res.Status != 401 || res.ErrorCode() != "mfa_required" {
		t.Fatalf("/auth/me while pending: %d %s", res.Status, res.Body)
	}
	if res := c.Do(http.MethodPost, "/api/v1/auth/2fa/verify", map[string]string{"code": "000000"}); res.Status != 422 {
		t.Fatalf("bad code: %d %s", res.Status, res.Body)
	}

	// TOTP codes from the current step were used by enrolTOTP: use the next
	// step's code (accepted thanks to the ±1 skew) to avoid the replay guard.
	code, _ := totp.GenerateCode(secret, time.Now().Add(30*time.Second))
	var me auth.Me
	c.Do(http.MethodPost, "/api/v1/auth/2fa/verify", map[string]string{"code": code}).Expect(t, 200).JSON(t, &me)
	if me.CSRFToken == "" || !me.User.TOTPEnabled || c.Cookie == pendingCookie {
		t.Fatalf("verify: %+v (session must rotate)", me)
	}
	c.CSRF = me.CSRFToken
	c.Do(http.MethodGet, "/api/v1/auth/me", nil).Expect(t, 200)

	// Replaying the same code on a new login fails.
	c2 := h.client()
	login(c2, authtest.AdminUsername, authtest.AdminPassword).Expect(t, 200)
	if res := c2.Do(http.MethodPost, "/api/v1/auth/2fa/verify", map[string]string{"code": code}); res.Status != 422 {
		t.Fatalf("replayed code accepted: %d", res.Status)
	}
	// A recovery code works exactly once.
	c2.Do(http.MethodPost, "/api/v1/auth/2fa/verify", map[string]string{"code": recovery[0]}).Expect(t, 200)
	c3 := h.client()
	c3.IP = "192.0.2.99"
	login(c3, authtest.AdminUsername, authtest.AdminPassword).Expect(t, 200)
	if res := c3.Do(http.MethodPost, "/api/v1/auth/2fa/verify", map[string]string{"code": recovery[0]}); res.Status != 422 {
		t.Fatalf("recovery code reused: %d", res.Status)
	}
	var left int
	h.scalar(&left, `SELECT cardinality(recovery_codes_hash) FROM users`)
	if left != 9 {
		t.Fatalf("recovery codes left: %d", left)
	}

	// Disable requires password and a valid code.
	if res := c.Do(http.MethodPost, "/api/v1/auth/2fa/disable", map[string]string{"password": "wrong-password-0", "code": recovery[1]}); res.Status != 422 {
		t.Fatalf("disable with wrong password: %d", res.Status)
	}
	c.Do(http.MethodPost, "/api/v1/auth/2fa/disable", map[string]string{"password": authtest.AdminPassword, "code": recovery[1]}).Expect(t, 204)
	var enabled bool
	h.scalar(&enabled, `SELECT totp_enabled FROM users`)
	if enabled {
		t.Fatal("2FA still enabled")
	}
	for action, n := range map[string]int{"auth.2fa_enabled": 1, "auth.2fa_disabled": 1} {
		if got := authtest.CountAudit(t, h.pool, action, true); got != n {
			t.Fatalf("%s audited %d times", action, got)
		}
	}
}

func TestTwoFactorAttemptsExhausted(t *testing.T) {
	h := newHarness(t)
	admin, _ := h.bootstrap()
	enrolTOTP(t, admin)

	c := h.client()
	login(c, authtest.AdminUsername, authtest.AdminPassword).Expect(t, 200)
	for i := 1; i <= 4; i++ {
		c.IP = "203.0.113." + string(rune('1'+i)) // stay below the per-IP verify limit
		c.Do(http.MethodPost, "/api/v1/auth/2fa/verify", map[string]string{"code": "111111"}).Expect(t, 422)
	}
	// The fifth failure also crosses the account lockout threshold.
	res := c.Do(http.MethodPost, "/api/v1/auth/2fa/verify", map[string]string{"code": "111111"})
	if res.Status != 401 || c.Cookie != "" {
		t.Fatalf("pending session must be destroyed: %d cookie=%q", res.Status, c.Cookie)
	}
	var sessions int
	h.scalar(&sessions, `SELECT count(*) FROM sessions WHERE mfa_pending`)
	if sessions != 0 {
		t.Fatalf("%d pending sessions left", sessions)
	}
	var locked bool
	h.scalar(&locked, `SELECT locked_until > now() FROM users`)
	if !locked {
		t.Fatal("2FA guessing must count towards the account lockout")
	}
}

func TestSessionsListAndRevoke(t *testing.T) {
	h := newHarness(t)
	admin, me := h.bootstrap()
	other, otherMe := authtest.Login(t, h.h, authtest.AdminUsername, authtest.AdminPassword)
	_ = otherMe

	var list struct {
		Items []auth.Session `json:"items"`
	}
	admin.Do(http.MethodGet, "/api/v1/auth/sessions", nil).Expect(t, 200).JSON(t, &list)
	if len(list.Items) != 2 {
		t.Fatalf("expected 2 sessions, got %d", len(list.Items))
	}
	var current, foreign string
	for _, s := range list.Items {
		if s.Current {
			current = s.ID
		} else {
			foreign = s.ID
		}
		if s.IP == nil || *s.IP != authtest.DefaultClientIP {
			t.Fatalf("session ip %v", s.IP)
		}
	}
	if current == "" || foreign == "" {
		t.Fatalf("current flag wrong: %+v", list.Items)
	}
	_ = me
	admin.Do(http.MethodDelete, "/api/v1/auth/sessions/"+foreign, nil).Expect(t, 204)
	other.Do(http.MethodGet, "/api/v1/auth/me", nil).Expect(t, 401)
	admin.Do(http.MethodDelete, "/api/v1/auth/sessions/"+foreign, nil).Expect(t, 404)
	admin.Do(http.MethodDelete, "/api/v1/auth/sessions/not-a-uuid", nil).Expect(t, 404)
	admin.Do(http.MethodDelete, "/api/v1/auth/sessions/"+current, nil).Expect(t, 204)
	if admin.Cookie != "" {
		t.Fatal("revoking the current session must clear the cookie")
	}
	if authtest.CountAudit(t, h.pool, "session.revoke", true) != 2 {
		t.Fatal("session revocations not audited")
	}
}

func TestSessionIdleExpiryAndCleanup(t *testing.T) {
	h := newHarness(t)
	admin, _ := h.bootstrap()

	// Activity older than a minute is recorded.
	h.exec(`UPDATE sessions SET last_seen_at = now() - interval '5 minutes'`)
	admin.Do(http.MethodGet, "/api/v1/auth/me", nil).Expect(t, 200)
	var fresh bool
	h.scalar(&fresh, `SELECT last_seen_at > now() - interval '10 seconds' FROM sessions`)
	if !fresh {
		t.Fatal("last_seen_at not updated")
	}

	// Idle timeout (720 min by default) and absolute expiry.
	h.exec(`UPDATE sessions SET last_seen_at = now() - interval '13 hours'`)
	admin.Do(http.MethodGet, "/api/v1/auth/me", nil).Expect(t, 401)
	h.exec(`UPDATE sessions SET last_seen_at = now(), expires_at = now() - interval '1 second'`)
	admin.Do(http.MethodGet, "/api/v1/auth/me", nil).Expect(t, 401)

	// The Starter purges dead sessions right away, live ones stay.
	authtest.Login(t, h.h, authtest.AdminUsername, authtest.AdminPassword)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	starter, ok := h.svc.Module().(core.Starter)
	if !ok {
		t.Fatal("auth module must implement core.Starter")
	}
	if err := starter.Start(ctx); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		var n int
		h.scalar(&n, `SELECT count(*) FROM sessions`)
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expired sessions not purged (%d left)", n)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
