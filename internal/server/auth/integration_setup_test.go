package auth_test

import (
	"encoding/json"
	"net/http"
	"sync"
	"testing"

	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/settings"
)

func TestSetupFlow(t *testing.T) {
	h := newHarness(t)
	c := h.client()

	var status auth.SetupStatus
	c.Do(http.MethodGet, "/api/v1/setup/status", nil).Expect(t, 200).JSON(t, &status)
	if !status.NeedsSetup || status.Version != "test" {
		t.Fatalf("status %+v", status)
	}
	needs, err := h.svc.NeedsSetup(t.Context())
	if err != nil || !needs {
		t.Fatalf("NeedsSetup = %v, %v", needs, err)
	}

	body := map[string]any{
		"setup_token": "wrong", "email": "Root@Example.TEST", "username": "root",
		"display_name": " Root ", "password": "Another-Strong-Pass-1", "instance_name": "My Lab", "locale": "fr",
	}
	// No token configured yet: setup is closed.
	if res := c.Do(http.MethodPost, "/api/v1/setup", body); res.Status != 401 || res.ErrorCode() != "invalid_token" {
		t.Fatalf("setup without configured token: %d %s", res.Status, res.Body)
	}
	h.svc.SetSetupToken(authtest.SetupToken)
	if res := c.Do(http.MethodPost, "/api/v1/setup", body); res.Status != 401 || res.ErrorCode() != "invalid_token" {
		t.Fatalf("wrong token: %d %s", res.Status, res.Body)
	}
	body["setup_token"] = authtest.SetupToken
	body["password"] = "short"
	if res := c.Do(http.MethodPost, "/api/v1/setup", body); res.Status != 422 {
		t.Fatalf("weak password: %d %s", res.Status, res.Body)
	}
	body["password"] = "Another-Strong-Pass-1"

	res := c.Do(http.MethodPost, "/api/v1/setup", body).Expect(t, http.StatusCreated)
	if c.Cookie == "" {
		t.Fatal("setup must open a session")
	}
	assertMeShape(t, res.Body)
	var me auth.Me
	res.JSON(t, &me)
	if me.User.Email != "root@example.test" || me.User.DisplayName != "Root" || me.User.Role.Name != "admin" ||
		me.User.Locale != "fr" || me.AuthMethod != "session" || me.CSRFToken == "" || me.SessionExpiresAt == nil ||
		len(me.Permissions) != 1 || me.Permissions[0] != "*" || me.User.LastLoginAt == nil {
		t.Fatalf("unexpected Me %+v", me)
	}
	if got := h.deps.Settings.String(settings.InstanceName); got != "My Lab" {
		t.Fatalf("instance.name = %q", got)
	}
	// The setup token is single use and setup is now closed.
	h.svc.SetSetupToken(authtest.SetupToken)
	if res := h.client().Do(http.MethodPost, "/api/v1/setup", body); res.Status != 409 || res.ErrorCode() != "setup_completed" {
		t.Fatalf("second setup: %d %s", res.Status, res.Body)
	}
	c.Do(http.MethodGet, "/api/v1/setup/status", nil).Expect(t, 200).JSON(t, &status)
	if status.NeedsSetup {
		t.Fatal("setup still needed after completion")
	}
	if authtest.CountAudit(t, h.pool, "auth.setup", true) != 1 || authtest.CountAudit(t, h.pool, "auth.setup", false) != 2 {
		t.Fatal("setup audit entries missing")
	}
}

func TestSetupConcurrentRequestsCreateOneAdmin(t *testing.T) {
	h := newHarness(t)
	h.svc.SetSetupToken(authtest.SetupToken)
	var wg sync.WaitGroup
	statuses := make([]int, 4)
	for i := range statuses {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c := authtest.NewClient(t, h.h)
			c.IP = "198.51.100." + string(rune('1'+i))
			statuses[i] = c.Do(http.MethodPost, "/api/v1/setup", map[string]any{
				"setup_token": authtest.SetupToken, "email": "a" + string(rune('a'+i)) + "@example.test",
				"username": "admin" + string(rune('a'+i)), "display_name": "", "password": "Race-Condition-Pass-7",
				"instance_name": "Race", "locale": "en",
			}).Status
		}(i)
	}
	wg.Wait()
	created := 0
	for _, s := range statuses {
		switch s {
		case 201:
			created++
		case 409, 401: // lost the race (or the token was already consumed)
		default:
			t.Fatalf("unexpected status %d", s)
		}
	}
	var users int
	h.scalar(&users, `SELECT count(*) FROM users`)
	if created != 1 || users != 1 {
		t.Fatalf("created=%d users=%d", created, users)
	}
}

// assertMeShape checks the exact JSON keys of Me and User (docs/api.md §1).
func assertMeShape(t *testing.T, raw []byte) {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	assertKeys(t, "Me", m, "user", "permissions", "csrf_token", "session_expires_at", "auth_method", "must_setup_2fa")
	var u map[string]json.RawMessage
	if err := json.Unmarshal(m["user"], &u); err != nil {
		t.Fatal(err)
	}
	assertKeys(t, "User", u, "id", "email", "username", "display_name", "role", "is_active", "totp_enabled",
		"locale", "must_change_password", "last_login_at", "created_at", "updated_at")
	var role map[string]json.RawMessage
	if err := json.Unmarshal(u["role"], &role); err != nil {
		t.Fatal(err)
	}
	assertKeys(t, "RoleRef", role, "id", "name")
}

func assertKeys(t *testing.T, what string, m map[string]json.RawMessage, keys ...string) {
	t.Helper()
	if len(m) != len(keys) {
		t.Fatalf("%s has %d keys, want %d: %v", what, len(m), len(keys), m)
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			t.Fatalf("%s is missing %q", what, k)
		}
	}
}
