package users

import (
	"testing"

	"github.com/infradash/infradash/internal/server/identity"
)

func TestIsAdminPerms(t *testing.T) {
	if !isAdminPerms([]string{"*"}) || !isAdminPerms([]string{"assets:read", "*"}) {
		t.Fatal("'*' must make an admin")
	}
	if isAdminPerms(nil) || isAdminPerms([]string{"users:write", "settings:write"}) {
		t.Fatal("only '*' makes an admin")
	}
}

func TestCanGrant(t *testing.T) {
	admin := &identity.Principal{Permissions: []string{"*"}}
	manager := &identity.Principal{Permissions: []string{"users:read", "users:write", "assets:read"}}
	cases := []struct {
		caller *identity.Principal
		perms  []string
		want   bool
	}{
		{admin, []string{"*"}, true},
		{admin, []string{"assets:write"}, true},
		{manager, []string{"assets:read"}, true},
		{manager, []string{}, true},
		{manager, []string{"assets:write"}, false},
		{manager, []string{"*"}, false},
		{nil, []string{}, false},
	}
	for _, c := range cases {
		if got := canGrant(c.caller, c.perms); got != c.want {
			t.Errorf("canGrant(%v, %v) = %v, want %v", c.caller, c.perms, got, c.want)
		}
	}
}

func TestLosesAdmin(t *testing.T) {
	admin := []string{"*"}
	viewer := []string{"overview:read"}
	cases := []struct {
		name          string
		before, after adminState
		want          bool
	}{
		{"demotion", adminState{true, admin}, adminState{true, viewer}, true},
		{"deactivation", adminState{true, admin}, adminState{false, admin}, true},
		{"no change", adminState{true, admin}, adminState{true, admin}, false},
		{"inactive admin changes", adminState{false, admin}, adminState{false, viewer}, false},
		{"promotion", adminState{true, viewer}, adminState{true, admin}, false},
		{"viewer deactivated", adminState{true, viewer}, adminState{false, viewer}, false},
	}
	for _, c := range cases {
		if got := losesAdmin(c.before, c.after); got != c.want {
			t.Errorf("%s: losesAdmin = %v, want %v", c.name, got, c.want)
		}
	}
}
