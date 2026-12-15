package users_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/httpx"
)

func TestUsersCRUD(t *testing.T) {
	h := newHarness(t)
	a := h.admin

	res := a.Do(http.MethodPost, "/api/v1/users", map[string]any{
		"email": "Ops@Example.TEST", "username": "Ops.One", "display_name": "Ops",
		"password": userPassword, "role_id": authtest.RoleID(t, h.pool, "operator"), "must_change_password": true,
	}).Expect(t, http.StatusCreated)
	assertExactKeys(t, "User", res.Body, "id", "email", "username", "display_name", "role", "is_active",
		"totp_enabled", "locale", "must_change_password", "last_login_at", "created_at", "updated_at")
	var ops auth.User
	res.JSON(t, &ops)
	if ops.Email != "ops@example.test" || ops.Role.Name != "operator" || !ops.MustChangePassword ||
		ops.LastLoginAt != nil || ops.Locale != "en" {
		t.Fatalf("created user %+v", ops)
	}

	// Uniqueness is case-insensitive.
	for _, body := range []map[string]any{
		{"email": "OPS@example.test", "username": "other", "password": userPassword, "role_id": ops.Role.ID, "display_name": ""},
		{"email": "x@example.test", "username": "ops.ONE", "password": userPassword, "role_id": ops.Role.ID, "display_name": ""},
	} {
		if res := a.Do(http.MethodPost, "/api/v1/users", body); res.Status != 409 {
			t.Fatalf("duplicate accepted: %d %s", res.Status, res.Body)
		}
	}
	if res := a.Do(http.MethodPost, "/api/v1/users", map[string]any{"email": "y@example.test", "username": "yy1",
		"password": userPassword, "display_name": "", "role_id": "0b9c7a1e-8d7c-4b41-9a51-3f4b8f6f7a10"}); res.Status != 422 {
		t.Fatalf("unknown role accepted: %d", res.Status)
	}
	h.createUser(a, "viewer1", "viewer", userPassword)

	var list httpx.List[auth.User]
	a.Do(http.MethodGet, "/api/v1/users?sort=-username&limit=2", nil).Expect(t, 200).JSON(t, &list)
	if list.Total != 3 || len(list.Items) != 2 || list.Items[0].Username != "viewer1" || list.Limit != 2 {
		t.Fatalf("list %+v", list)
	}
	a.Do(http.MethodGet, "/api/v1/users?q=OPS&is_active=true", nil).Expect(t, 200).JSON(t, &list)
	if list.Total != 1 || list.Items[0].ID != ops.ID {
		t.Fatalf("search %+v", list)
	}
	a.Do(http.MethodGet, "/api/v1/users?role_id="+authtest.RoleID(t, h.pool, "viewer"), nil).Expect(t, 200).JSON(t, &list)
	if list.Total != 1 || list.Items[0].Username != "viewer1" {
		t.Fatalf("role filter %+v", list)
	}
	a.Do(http.MethodGet, "/api/v1/users?q=%25", nil).Expect(t, 200).JSON(t, &list)
	if list.Total != 0 {
		t.Fatal("LIKE wildcards must be escaped")
	}
	a.Do(http.MethodGet, "/api/v1/users?sort=password_hash", nil).Expect(t, 422)

	var got auth.User
	a.Do(http.MethodGet, "/api/v1/users/"+ops.ID, nil).Expect(t, 200).JSON(t, &got)
	if got.ID != ops.ID {
		t.Fatal("get returned another user")
	}
	a.Do(http.MethodGet, "/api/v1/users/0b9c7a1e-8d7c-4b41-9a51-3f4b8f6f7a10", nil).Expect(t, 404)

	a.Do(http.MethodPatch, "/api/v1/users/"+ops.ID, map[string]any{"display_name": "Operations", "locale": "fr",
		"role_id": authtest.RoleID(t, h.pool, "viewer")}).Expect(t, 200).JSON(t, &got)
	if got.DisplayName != "Operations" || got.Locale != "fr" || got.Role.Name != "viewer" {
		t.Fatalf("patched user %+v", got)
	}
	a.Do(http.MethodDelete, "/api/v1/users/"+ops.ID, nil).Expect(t, 204)
	a.Do(http.MethodGet, "/api/v1/users/"+ops.ID, nil).Expect(t, 404)

	for action, n := range map[string]int{"user.create": 2, "user.update": 1, "user.delete": 1} {
		if got := authtest.CountAudit(t, h.pool, action, true); got != n {
			t.Errorf("%s audited %d times, want %d", action, got, n)
		}
	}
	// Audit metadata never contains secrets.
	var meta string
	h.scalar(&meta, `SELECT string_agg(metadata::text, ' ') FROM audit_logs`)
	if strings.Contains(meta, userPassword) || strings.Contains(meta, "argon2id") {
		t.Fatal("password material leaked into the audit log")
	}
}

func TestLastAdminAndSelfGuards(t *testing.T) {
	h := newHarness(t)
	a := h.admin
	self := h.me.User.ID

	if res := a.Do(http.MethodDelete, "/api/v1/users/"+self, nil); res.Status != 409 {
		t.Fatalf("self delete: %d", res.Status)
	}
	if res := a.Do(http.MethodPatch, "/api/v1/users/"+self, map[string]any{"is_active": false}); res.Status != 409 {
		t.Fatalf("self deactivate: %d", res.Status)
	}
	viewerRole := authtest.RoleID(t, h.pool, "viewer")
	if res := a.Do(http.MethodPatch, "/api/v1/users/"+self, map[string]any{"role_id": viewerRole}); res.Status != 409 {
		t.Fatalf("last admin demoted: %d %s", res.Status, res.Body)
	}

	second := h.createUser(a, "admin2", "admin", userPassword)
	c2, _ := authtest.Login(t, h.h, "admin2", userPassword)
	// With a second admin, demoting the first one is fine...
	a.Do(http.MethodPatch, "/api/v1/users/"+self, map[string]any{"role_id": viewerRole}).Expect(t, 200)
	// ...but the remaining admin cannot be removed by anybody.
	if res := c2.Do(http.MethodPatch, "/api/v1/users/"+second.ID, map[string]any{"role_id": viewerRole}); res.Status != 409 {
		t.Fatalf("last admin self-demotion: %d", res.Status)
	}
	// The demoted user lost users:write immediately (permissions are re-read per request).
	if res := a.Do(http.MethodGet, "/api/v1/users", nil); res.Status != 403 {
		t.Fatalf("demoted user still has access: %d", res.Status)
	}

	// Deactivation revokes the target's sessions.
	victim := h.createUser(c2, "victim", "operator", userPassword)
	vc, _ := authtest.Login(t, h.h, "victim", userPassword)
	vc.Do(http.MethodGet, "/api/v1/auth/me", nil).Expect(t, 200)
	c2.Do(http.MethodPatch, "/api/v1/users/"+victim.ID, map[string]any{"is_active": false}).Expect(t, 200)
	vc.Do(http.MethodGet, "/api/v1/auth/me", nil).Expect(t, 401)
	var sessions int
	h.scalar(&sessions, `SELECT count(*) FROM sessions WHERE user_id = $1`, victim.ID)
	if sessions != 0 {
		t.Fatalf("%d sessions left after deactivation", sessions)
	}
}

func TestResetPasswordAnd2FA(t *testing.T) {
	h := newHarness(t)
	a := h.admin
	u := h.createUser(a, "forgetful", "operator", userPassword)
	uc, _ := authtest.Login(t, h.h, "forgetful", userPassword)

	if res := a.Do(http.MethodPost, "/api/v1/users/"+u.ID+"/reset-password",
		map[string]any{"new_password": "forgetful", "must_change_password": true}); res.Status != 422 {
		t.Fatalf("policy not enforced: %d", res.Status)
	}
	h.exec(`UPDATE users SET failed_login_count = 5, locked_until = now() + interval '1 hour',
		totp_enabled = true, totp_secret_enc = '\x01' WHERE id = $1`, u.ID)
	a.Do(http.MethodPost, "/api/v1/users/"+u.ID+"/reset-password",
		map[string]any{"new_password": "Reset-By-Admin-2026", "must_change_password": true}).Expect(t, 204)
	uc.Do(http.MethodGet, "/api/v1/auth/me", nil).Expect(t, 401)

	a.Do(http.MethodPost, "/api/v1/users/"+u.ID+"/reset-2fa", nil).Expect(t, 204)
	var totp bool
	h.scalar(&totp, `SELECT totp_enabled OR totp_secret_enc IS NOT NULL FROM users WHERE id = $1`, u.ID)
	if totp {
		t.Fatal("2FA not reset")
	}
	_, me := authtest.Login(t, h.h, "forgetful", "Reset-By-Admin-2026")
	if !me.User.MustChangePassword {
		t.Fatal("must_change_password not set")
	}
	for _, action := range []string{"user.reset_password", "user.reset_2fa"} {
		if authtest.CountAudit(t, h.pool, action, true) != 1 {
			t.Errorf("%s not audited", action)
		}
	}
}

func TestPrivilegeEscalationIsBlocked(t *testing.T) {
	h := newHarness(t)
	a := h.admin
	var role struct {
		ID string `json:"id"`
	}
	a.Do(http.MethodPost, "/api/v1/roles", map[string]any{"name": "User managers", "description": "",
		"permissions": []string{"users:read", "users:write", "assets:read"}}).Expect(t, 201).JSON(t, &role)
	mgr := h.createUser(a, "manager", "User managers", userPassword)
	mc, _ := authtest.Login(t, h.h, "manager", userPassword)
	adminRole := authtest.RoleID(t, h.pool, "admin")

	checks := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{"create admin", http.MethodPost, "/api/v1/users", map[string]any{"email": "evil@example.test", "username": "evil",
			"display_name": "", "password": userPassword, "role_id": adminRole}},
		{"self promotion", http.MethodPatch, "/api/v1/users/" + mgr.ID, map[string]any{"role_id": adminRole}},
		{"reset admin password", http.MethodPost, "/api/v1/users/" + h.me.User.ID + "/reset-password",
			map[string]any{"new_password": "Takeover-Attempt-1", "must_change_password": false}},
		{"reset admin 2fa", http.MethodPost, "/api/v1/users/" + h.me.User.ID + "/reset-2fa", nil},
		{"edit admin", http.MethodPatch, "/api/v1/users/" + h.me.User.ID, map[string]any{"display_name": "pwned"}},
		{"delete admin", http.MethodDelete, "/api/v1/users/" + h.me.User.ID, nil},
		{"star role", http.MethodPost, "/api/v1/roles", map[string]any{"name": "root", "permissions": []string{"*"}}},
		{"widen own role", http.MethodPatch, "/api/v1/roles/" + role.ID, map[string]any{"permissions": []string{"users:write", "settings:write"}}},
		{"wide token", http.MethodPost, "/api/v1/tokens", map[string]any{"name": "t", "kind": "api", "permissions": []string{"assets:write"}}},
	}
	for _, c := range checks {
		if res := mc.Do(c.method, c.path, c.body); res.Status != 403 {
			t.Errorf("%s: got %d %s, want 403", c.name, res.Status, res.Body)
		}
	}
	// The viewer role grants permissions the manager does not hold.
	if res := mc.Do(http.MethodPost, "/api/v1/users", map[string]any{"email": "v@example.test", "username": "v-user",
		"display_name": "", "password": userPassword, "role_id": authtest.RoleID(t, h.pool, "viewer")}); res.Status != 403 {
		t.Errorf("assigning the viewer role: %d", res.Status)
	}
	// Within their own permissions everything works.
	mc.Do(http.MethodPost, "/api/v1/roles", map[string]any{"name": "Readers", "permissions": []string{"assets:read"}}).Expect(t, 201)
	reader := h.createUser(mc, "reader", "Readers", userPassword)
	mc.Do(http.MethodPost, "/api/v1/users/"+reader.ID+"/reset-password",
		map[string]any{"new_password": "Reader-New-Pass-1", "must_change_password": true}).Expect(t, 204)
	mc.Do(http.MethodPost, "/api/v1/tokens", map[string]any{"name": "ci", "kind": "api", "permissions": []string{"assets:read"}}).Expect(t, 201)
}
