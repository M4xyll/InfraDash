package users

import (
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

// isAdminPerms reports whether a permission set grants everything ("*"). An
// administrator is an active user whose role grants "*".
func isAdminPerms(perms []string) bool { return identity.Grants(perms, identity.PermAll) }

// canGrant reports whether caller holds every permission of perms. It stops
// privilege escalation: a users:write holder cannot hand out, or take over
// accounts holding, permissions they do not have themselves.
func canGrant(caller *identity.Principal, perms []string) bool {
	return caller != nil && identity.IsSubset(perms, caller.Permissions)
}

// errExceedsPrivileges is returned when canGrant fails.
func errExceedsPrivileges() *httpx.Error {
	return httpx.Forbidden("This would grant or affect permissions you do not hold yourself")
}

// errLastAdmin is returned when a change would leave no active administrator.
func errLastAdmin() *httpx.Error {
	return httpx.Conflict("This change would leave the instance without an active administrator")
}

// adminState describes whether a user counts as an active administrator.
type adminState struct {
	active bool
	perms  []string
}

func (a adminState) isAdmin() bool { return a.active && isAdminPerms(a.perms) }

// losesAdmin reports whether moving a user from before to after removes an
// active administrator; the caller must then check another one remains.
func losesAdmin(before, after adminState) bool {
	return before.isAdmin() && !after.isAdmin()
}
