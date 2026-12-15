package users

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

func (m *Module) auditRole(ctx context.Context, action, roleID string, meta map[string]any) {
	m.audit.Log(ctx, audit.Entry{Action: action, TargetType: "role", TargetID: roleID, Metadata: meta})
}

// createRole creates a custom role whose permissions the caller holds.
func (m *Module) createRole(ctx context.Context, caller *identity.Principal, in *roleRequest) (Role, error) {
	perms, err := in.validate(true)
	if err != nil {
		return Role{}, err
	}
	if !canGrant(caller, perms) {
		return Role{}, errExceedsPrivileges()
	}
	id, err := insertRole(ctx, m.pool, *in.Name, *in.Description, perms)
	if err != nil {
		return Role{}, mapRoleConflict(err)
	}
	m.auditRole(ctx, "role.create", id, map[string]any{"name": *in.Name, "permissions": perms})
	return getRole(ctx, m.pool, id, errRoleNotFound())
}

// updateRole edits a custom role. System roles are immutable; removing "*"
// from a role is refused when it would leave no active administrator.
func (m *Module) updateRole(ctx context.Context, caller *identity.Principal, id string, in *roleRequest) (Role, error) {
	perms, err := in.validate(false)
	if err != nil {
		return Role{}, err
	}
	err = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		if err := lockAdminGuard(ctx, tx); err != nil {
			return err
		}
		role, err := getRole(ctx, tx, id, errRoleNotFound())
		if err != nil {
			return err
		}
		if role.IsSystem {
			return httpx.Conflict("System roles cannot be modified")
		}
		if !canGrant(caller, role.Permissions) || (perms != nil && !canGrant(caller, perms)) {
			return errExceedsPrivileges()
		}
		if perms != nil && isAdminPerms(role.Permissions) && !isAdminPerms(perms) && role.UserCount > 0 {
			n, err := countActiveAdminsOutsideRole(ctx, tx, id)
			if err != nil {
				return err
			}
			if n == 0 {
				return errLastAdmin()
			}
		}
		return mapRoleConflict(updateRole(ctx, tx, id, in.Name, in.Description, perms))
	})
	if err != nil {
		return Role{}, err
	}
	meta := map[string]any{"fields": roleChangedFields(in)}
	if perms != nil {
		meta["permissions"] = perms
	}
	m.auditRole(ctx, "role.update", id, meta)
	return getRole(ctx, m.pool, id, errRoleNotFound())
}

// deleteRole deletes an unused custom role.
func (m *Module) deleteRole(ctx context.Context, caller *identity.Principal, id string) error {
	var role Role
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		var err error
		if role, err = getRole(ctx, tx, id, errRoleNotFound()); err != nil {
			return err
		}
		if role.IsSystem {
			return httpx.Conflict("System roles cannot be deleted")
		}
		if role.UserCount > 0 {
			return httpx.Conflict(fmt.Sprintf("The role is still assigned to %d user(s)", role.UserCount))
		}
		if !canGrant(caller, role.Permissions) {
			return errExceedsPrivileges()
		}
		return mapRoleConflict(deleteRole(ctx, tx, id))
	})
	if err != nil {
		return err
	}
	m.auditRole(ctx, "role.delete", id, map[string]any{"name": role.Name})
	return nil
}

func roleChangedFields(in *roleRequest) []string {
	out := []string{}
	if in.Name != nil {
		out = append(out, "name")
	}
	if in.Description != nil {
		out = append(out, "description")
	}
	if in.Permissions != nil {
		out = append(out, "permissions")
	}
	return out
}
