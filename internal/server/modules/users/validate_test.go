package users

import (
	"reflect"
	"testing"

	"github.com/infradash/infradash/internal/server/httpx"
)

func fieldErrors(t *testing.T, err error) map[string]string {
	t.Helper()
	if err == nil {
		return nil
	}
	e, ok := httpx.AsError(err)
	if !ok || e.Status != 422 {
		t.Fatalf("expected a 422 validation error, got %v", err)
	}
	return e.Details
}

func TestCreateUserRequestValidation(t *testing.T) {
	in := createUserRequest{Email: "  Bob@Example.COM ", Username: " bob.ops ", DisplayName: " Bob ",
		Password: "Strong-Enough-Pass-1", RoleID: "0b9c7a1e-8d7c-4b41-9a51-3f4b8f6f7a10"}
	in.normalize()
	if err := in.validate(); err != nil {
		t.Fatalf("valid request rejected: %v", err)
	}
	if in.Email != "bob@example.com" || in.Username != "bob.ops" || in.DisplayName != "Bob" {
		t.Fatalf("not normalised: %+v", in)
	}

	bad := createUserRequest{Email: "nope", Username: "x", Password: "bob.ops", RoleID: "zz"}
	bad.normalize()
	errs := fieldErrors(t, bad.validate())
	for _, f := range []string{"email", "username", "password", "role_id"} {
		if errs[f] == "" {
			t.Errorf("missing error for %s: %v", f, errs)
		}
	}
	for _, u := range []string{"ab", "has space", "user@name", "toolong-toolong-toolong-toolong-x", "é-user"} {
		in := createUserRequest{Email: "a@b.co", Username: u, Password: "Strong-Enough-Pass-1",
			RoleID: "0b9c7a1e-8d7c-4b41-9a51-3f4b8f6f7a10"}
		if fieldErrors(t, in.validate())["username"] == "" {
			t.Errorf("username %q accepted", u)
		}
	}
}

func TestUpdateUserRequestValidation(t *testing.T) {
	email, locale, role := " NEW@Example.com ", "de", "not-a-uuid"
	in := updateUserRequest{Email: &email, Locale: &locale, RoleID: &role}
	in.normalize()
	if *in.Email != "new@example.com" {
		t.Fatalf("email not normalised: %q", *in.Email)
	}
	errs := fieldErrors(t, in.validate())
	if errs["locale"] == "" || errs["role_id"] == "" || errs["email"] != "" {
		t.Fatalf("unexpected errors %v", errs)
	}
	active := false
	fields := (&updateUserRequest{IsActive: &active, Email: &email}).changedFields()
	if !reflect.DeepEqual(fields, []string{"email", "is_active"}) {
		t.Fatalf("changed fields %v", fields)
	}
}

func TestNormalizePermissions(t *testing.T) {
	v := httpx.NewValidator()
	got := normalizePermissions(v, "permissions", []string{"assets:read", " assets:read", "ipam:write"})
	if !v.Valid() || !reflect.DeepEqual(got, []string{"assets:read", "ipam:write"}) {
		t.Fatalf("got %v (%v)", got, v.Err())
	}
	v = httpx.NewValidator()
	if got := normalizePermissions(v, "permissions", []string{"assets:read", "*"}); !reflect.DeepEqual(got, []string{"*"}) {
		t.Fatalf("'*' must absorb the rest, got %v", got)
	}
	v = httpx.NewValidator()
	normalizePermissions(v, "permissions", []string{"*", "root:all"})
	if v.Valid() {
		t.Fatal("unknown permission accepted after '*'")
	}
}

func TestRoleRequestValidation(t *testing.T) {
	name, perms := "  Network team ", []string{"ipam:read", "ipam:write"}
	in := roleRequest{Name: &name, Permissions: &perms}
	got, err := in.validate(true)
	if err != nil || *in.Name != "Network team" || *in.Description != "" || len(got) != 2 {
		t.Fatalf("valid create rejected: %v %+v", err, in)
	}
	if _, err := (&roleRequest{}).validate(true); fieldErrors(t, err)["name"] == "" {
		t.Fatal("create without name accepted")
	}
	empty := ""
	if _, err := (&roleRequest{Name: &empty}).validate(false); fieldErrors(t, err)["name"] == "" {
		t.Fatal("empty name accepted")
	}
	unknown := []string{"nope"}
	if _, err := (&roleRequest{Permissions: &unknown}).validate(false); fieldErrors(t, err)["permissions"] == "" {
		t.Fatal("unknown permission accepted")
	}
	if got, err := (&roleRequest{}).validate(false); err != nil || got != nil {
		t.Fatal("empty patch must be valid and leave permissions unchanged")
	}
}

func TestCreateTokenRequestValidation(t *testing.T) {
	kiosk := createTokenRequest{Name: " TV ", Kind: "kiosk", Permissions: []string{"*"}}
	perms, err := kiosk.validate()
	if err != nil || !reflect.DeepEqual(perms, []string{"overview:read"}) || kiosk.Name != "TV" {
		t.Fatalf("kiosk: %v %v", perms, err)
	}
	if _, err := (&createTokenRequest{Name: "ci", Kind: "api"}).validate(); fieldErrors(t, err)["permissions"] == "" {
		t.Fatal("api token without permissions accepted")
	}
	if _, err := (&createTokenRequest{Name: "ci", Kind: "root", Permissions: []string{"assets:read"}}).validate(); fieldErrors(t, err)["kind"] == "" {
		t.Fatal("unknown kind accepted")
	}
	for _, days := range []int{0, 3651, -1} {
		d := days
		if _, err := (&createTokenRequest{Name: "ci", Kind: "api", Permissions: []string{"assets:read"}, ExpiresInDays: &d}).validate(); fieldErrors(t, err)["expires_in_days"] == "" {
			t.Errorf("expires_in_days=%d accepted", d)
		}
	}
	d := 3650
	if _, err := (&createTokenRequest{Name: "ci", Kind: "api", Permissions: []string{"assets:read"}, ExpiresInDays: &d}).validate(); err != nil {
		t.Fatalf("3650 days rejected: %v", err)
	}
}

func TestBuildUserWhere(t *testing.T) {
	active := true
	where, args := buildUserWhere(userFilter{Q: "50%_off", RoleID: "r1", IsActive: &active})
	want := ` WHERE (u.username ILIKE $1 OR u.email ILIKE $1 OR u.display_name ILIKE $1) AND u.role_id = $2 AND u.is_active = $3`
	if where != want {
		t.Fatalf("where = %q", where)
	}
	if !reflect.DeepEqual(args, []any{`%50\%\_off%`, "r1", true}) {
		t.Fatalf("args = %v", args)
	}
	if where, args := buildUserWhere(userFilter{}); where != "" || len(args) != 0 {
		t.Fatalf("empty filter: %q %v", where, args)
	}
}

func TestUserSortsAllowList(t *testing.T) {
	for k, v := range userSorts {
		if v == "" {
			t.Errorf("sort %q maps to an empty clause", k)
		}
	}
	if _, ok := userSorts["password_hash"]; ok {
		t.Fatal("unexpected sort key")
	}
}
