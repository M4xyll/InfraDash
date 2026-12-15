package users_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/identity"
	"github.com/infradash/infradash/internal/server/modules/users"
)

func TestRolesCRUD(t *testing.T) {
	h := newHarness(t)
	a := h.admin

	var list struct {
		Items []users.Role `json:"items"`
	}
	res := a.Do(http.MethodGet, "/api/v1/roles", nil).Expect(t, 200)
	res.JSON(t, &list)
	if len(list.Items) != 3 || list.Items[0].Name != "admin" || !list.Items[0].IsSystem || list.Items[0].UserCount != 1 {
		t.Fatalf("system roles %+v", list.Items)
	}
	var raw struct {
		Items []json.RawMessage `json:"items"`
	}
	res.JSON(t, &raw)
	assertExactKeys(t, "Role", raw.Items[0], "id", "name", "description", "permissions", "is_system",
		"user_count", "created_at", "updated_at")

	if r := a.Do(http.MethodPost, "/api/v1/roles", map[string]any{"name": "x", "permissions": []string{"root:all"}}); r.Status != 422 {
		t.Fatalf("unknown permission: %d", r.Status)
	}
	var role users.Role
	a.Do(http.MethodPost, "/api/v1/roles", map[string]any{"name": "Network", "description": "IPAM team",
		"permissions": []string{"ipam:read", "ipam:write", "ipam:read"}}).Expect(t, 201).JSON(t, &role)
	if role.IsSystem || len(role.Permissions) != 2 || role.Description != "IPAM team" {
		t.Fatalf("created role %+v", role)
	}
	if r := a.Do(http.MethodPost, "/api/v1/roles", map[string]any{"name": "NETWORK", "permissions": []string{}}); r.Status != 409 {
		t.Fatalf("duplicate name: %d", r.Status)
	}
	a.Do(http.MethodPatch, "/api/v1/roles/"+role.ID, map[string]any{"permissions": []string{"ipam:read"}}).Expect(t, 200).JSON(t, &role)
	if len(role.Permissions) != 1 || role.Name != "Network" {
		t.Fatalf("patched role %+v", role)
	}
	adminRole := authtest.RoleID(t, h.pool, "admin")
	if r := a.Do(http.MethodPatch, "/api/v1/roles/"+adminRole, map[string]any{"name": "boss"}); r.Status != 409 {
		t.Fatalf("system role patch: %d", r.Status)
	}
	if r := a.Do(http.MethodDelete, "/api/v1/roles/"+adminRole, nil); r.Status != 409 {
		t.Fatalf("system role delete: %d", r.Status)
	}

	h.createUser(a, "netops", "Network", userPassword)
	if r := a.Do(http.MethodDelete, "/api/v1/roles/"+role.ID, nil); r.Status != 409 {
		t.Fatalf("role in use deleted: %d", r.Status)
	}
	var unused users.Role
	a.Do(http.MethodPost, "/api/v1/roles", map[string]any{"name": "Unused", "permissions": []string{"assets:read"}}).
		Expect(t, 201).JSON(t, &unused)
	a.Do(http.MethodDelete, "/api/v1/roles/"+unused.ID, nil).Expect(t, 204)
	a.Do(http.MethodDelete, "/api/v1/roles/"+unused.ID, nil).Expect(t, 404)

	// A custom '*' role: stripping '*' is refused when its members are the only admins.
	var super users.Role
	a.Do(http.MethodPost, "/api/v1/roles", map[string]any{"name": "Super", "permissions": []string{"*"}}).Expect(t, 201).JSON(t, &super)
	a.Do(http.MethodPatch, "/api/v1/users/"+h.me.User.ID, map[string]any{"role_id": super.ID}).Expect(t, 200)
	if r := a.Do(http.MethodPatch, "/api/v1/roles/"+super.ID, map[string]any{"permissions": []string{"assets:read"}}); r.Status != 409 {
		t.Fatalf("last admin role stripped: %d %s", r.Status, r.Body)
	}

	for action, n := range map[string]int{"role.create": 3, "role.update": 1, "role.delete": 1} {
		if got := authtest.CountAudit(t, h.pool, action, true); got != n {
			t.Errorf("%s audited %d times, want %d", action, got, n)
		}
	}
}

func TestPermissionsCatalog(t *testing.T) {
	h := newHarness(t)
	var out struct {
		Items []identity.PermissionInfo `json:"items"`
	}
	h.admin.Do(http.MethodGet, "/api/v1/permissions", nil).Expect(t, 200).JSON(t, &out)
	if len(out.Items) != len(identity.Catalog) || out.Items[0].Key == "" || out.Items[0].Group == "" {
		t.Fatalf("catalog %+v", out.Items)
	}
	authtest.NewClient(t, h.h).Do(http.MethodGet, "/api/v1/permissions", nil).Expect(t, 401)
}

func TestAPITokens(t *testing.T) {
	h := newHarness(t)
	a := h.admin

	res := a.Do(http.MethodPost, "/api/v1/tokens", map[string]any{"name": "CI", "kind": "api",
		"permissions": []string{"assets:read", "ipam:read"}, "expires_in_days": 30}).Expect(t, 201)
	assertExactKeys(t, "CreatedToken", res.Body, "token", "secret", "kiosk_url")
	var created users.CreatedToken
	res.JSON(t, &created)
	var rawTok struct {
		Token json.RawMessage `json:"token"`
	}
	res.JSON(t, &rawTok)
	assertExactKeys(t, "ApiToken", rawTok.Token, "id", "name", "kind", "token_prefix", "permissions", "user",
		"expires_at", "last_used_at", "last_used_ip", "revoked_at", "created_at")
	if !strings.HasPrefix(created.Secret, "idt_") || len(created.Secret) != 44 || created.KioskURL != nil ||
		created.Token.TokenPrefix != created.Secret[:12] || created.Token.ExpiresAt == nil ||
		created.Token.User.Username != authtest.AdminUsername {
		t.Fatalf("created token %+v", created)
	}
	var stored int
	h.scalar(&stored, `SELECT count(*) FROM api_tokens WHERE token_hash = sha256($1::bytea)`, []byte(created.Secret))
	if stored != 1 {
		t.Fatal("token hash not stored as sha256(secret)")
	}

	// The token authenticates, cannot create tokens and holds only its permissions.
	tc := authtest.NewClient(t, h.h)
	tc.Bearer = created.Secret
	tc.Do(http.MethodGet, "/api/v1/tokens", nil).Expect(t, 200)
	if r := tc.Do(http.MethodPost, "/api/v1/tokens", map[string]any{"name": "x", "kind": "api", "permissions": []string{"assets:read"}}); r.Status != 403 {
		t.Fatalf("token created a token: %d", r.Status)
	}
	if r := tc.Do(http.MethodGet, "/api/v1/users", nil); r.Status != 403 {
		t.Fatalf("token exceeded its permissions: %d", r.Status)
	}

	var kiosk users.CreatedToken
	a.Do(http.MethodPost, "/api/v1/tokens", map[string]any{"name": "Lobby TV", "kind": "kiosk",
		"permissions": []string{"*"}}).Expect(t, 201).JSON(t, &kiosk)
	if kiosk.KioskURL == nil || *kiosk.KioskURL != "/tv#token="+kiosk.Secret ||
		len(kiosk.Token.Permissions) != 1 || kiosk.Token.Permissions[0] != "overview:read" || kiosk.Token.ExpiresAt != nil {
		t.Fatalf("kiosk token %+v", kiosk)
	}

	// Ownership: another user cannot see or revoke the admin's tokens.
	h.createUser(a, "opsy", "operator", userPassword)
	oc, _ := authtest.Login(t, h.h, "opsy", userPassword)
	if r := oc.Do(http.MethodGet, "/api/v1/tokens?user_id="+h.me.User.ID, nil); r.Status != 403 {
		t.Fatalf("listing others' tokens: %d", r.Status)
	}
	if r := oc.Do(http.MethodDelete, "/api/v1/tokens/"+created.Token.ID, nil); r.Status != 404 {
		t.Fatalf("revoking others' token: %d", r.Status)
	}
	var list struct {
		Items []users.APIToken `json:"items"`
	}
	oc.Do(http.MethodGet, "/api/v1/tokens", nil).Expect(t, 200).JSON(t, &list)
	if len(list.Items) != 0 {
		t.Fatalf("operator sees %d tokens", len(list.Items))
	}
	a.Do(http.MethodGet, "/api/v1/tokens", nil).Expect(t, 200).JSON(t, &list)
	if len(list.Items) != 2 || list.Items[0].ID != kiosk.Token.ID { // newest first
		t.Fatalf("admin tokens %+v", list.Items)
	}

	a.Do(http.MethodDelete, "/api/v1/tokens/"+created.Token.ID, nil).Expect(t, 204)
	a.Do(http.MethodDelete, "/api/v1/tokens/"+created.Token.ID, nil).Expect(t, 204) // idempotent
	tc.Do(http.MethodGet, "/api/v1/tokens", nil).Expect(t, 401)

	if authtest.CountAudit(t, h.pool, "token.create", true) != 2 || authtest.CountAudit(t, h.pool, "token.revoke", true) != 1 {
		t.Fatal("token audit entries missing")
	}
	var meta string
	h.scalar(&meta, `SELECT string_agg(metadata::text, ' ') FROM audit_logs`)
	if strings.Contains(meta, created.Secret[4:]) || strings.Contains(meta, kiosk.Secret[4:]) {
		t.Fatal("token secret leaked into the audit log")
	}
}
