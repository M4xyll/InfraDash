package users

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

func errRoleIDUnknown() error { return httpx.FieldError("role_id", "does not exist") }

func (m *Module) auditUser(ctx context.Context, action, userID string, meta map[string]any) {
	m.audit.Log(ctx, audit.Entry{Action: action, TargetType: "user", TargetID: userID, Metadata: meta})
}

// createUser creates an account with a role the caller is allowed to grant.
func (m *Module) createUser(ctx context.Context, caller *identity.Principal, in *createUserRequest) (User, error) {
	in.normalize()
	if err := in.validate(); err != nil {
		return User{}, err
	}
	role, err := getRole(ctx, m.pool, in.RoleID, errRoleIDUnknown())
	if err != nil {
		return User{}, err
	}
	if !canGrant(caller, role.Permissions) {
		return User{}, errExceedsPrivileges()
	}
	hash, err := m.auth.HashPassword(ctx, in.Password)
	if err != nil {
		return User{}, err
	}
	id, err := insertUser(ctx, m.pool, in, hash)
	if err != nil {
		return User{}, mapUserConflict(err)
	}
	u, err := getUser(ctx, m.pool, id)
	if err != nil {
		return User{}, err
	}
	m.auditUser(ctx, "user.create", id, map[string]any{
		"username": u.Username, "email": u.Email, "role": role.Name,
		"must_change_password": in.MustChangePassword,
	})
	return u, nil
}

// updateUser applies a partial update with the self and last-admin guards.
func (m *Module) updateUser(ctx context.Context, caller *identity.Principal, id string, in *updateUserRequest) (User, error) {
	in.normalize()
	if err := in.validate(); err != nil {
		return User{}, err
	}
	var deactivated bool
	var newRole string
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		if err := lockAdminGuard(ctx, tx); err != nil {
			return err
		}
		target, err := getUser(ctx, tx, id)
		if err != nil {
			return err
		}
		if !canGrant(caller, target.RolePermissions) {
			return errExceedsPrivileges()
		}
		before := adminState{active: target.IsActive, perms: target.RolePermissions}
		after := before
		if in.RoleID != nil && *in.RoleID != target.Role.ID {
			role, err := getRole(ctx, tx, *in.RoleID, errRoleIDUnknown())
			if err != nil {
				return err
			}
			if !canGrant(caller, role.Permissions) {
				return errExceedsPrivileges()
			}
			after.perms, newRole = role.Permissions, role.Name
		}
		if in.IsActive != nil {
			if !*in.IsActive && target.ID == caller.UserID {
				return httpx.Conflict("You cannot deactivate your own account")
			}
			after.active = *in.IsActive
		}
		if losesAdmin(before, after) {
			n, err := countOtherActiveAdmins(ctx, tx, target.ID)
			if err != nil {
				return err
			}
			if n == 0 {
				return errLastAdmin()
			}
		}
		deactivated = before.active && !after.active
		return mapUserConflict(updateUser(ctx, tx, id, in))
	})
	if err != nil {
		return User{}, err
	}
	meta := map[string]any{"fields": in.changedFields()}
	if newRole != "" {
		meta["role"] = newRole
	}
	if in.IsActive != nil {
		meta["is_active"] = *in.IsActive
	}
	if deactivated {
		n, err := m.auth.RevokeUserSessions(ctx, id, "")
		if err != nil {
			return User{}, err
		}
		meta["sessions_revoked"] = n
	}
	m.auditUser(ctx, "user.update", id, meta)
	return getUser(ctx, m.pool, id)
}

// resetPassword sets a new password chosen by an administrator and revokes
// the target's sessions (except the caller's current one when resetting
// their own password).
func (m *Module) resetPassword(ctx context.Context, caller *identity.Principal, id string, in *resetPasswordRequest) error {
	target, err := getUser(ctx, m.pool, id)
	if err != nil {
		return err
	}
	if !canGrant(caller, target.RolePermissions) {
		return errExceedsPrivileges()
	}
	if err := auth.CheckPasswordPolicy(in.NewPassword, target.Username, target.Email); err != nil {
		return httpx.FieldError("new_password", err.Error())
	}
	hash, err := m.auth.HashPassword(ctx, in.NewPassword)
	if err != nil {
		return err
	}
	if err := m.repo.setPassword(ctx, id, hash, in.MustChangePassword); err != nil {
		return err
	}
	except := ""
	if target.ID == caller.UserID && caller.IsSession() {
		except = caller.SessionID
	}
	n, err := m.auth.RevokeUserSessions(ctx, id, except)
	if err != nil {
		return err
	}
	m.auditUser(ctx, "user.reset_password", id, map[string]any{
		"must_change_password": in.MustChangePassword, "sessions_revoked": n,
	})
	return nil
}

// reset2FA removes the target's TOTP enrolment (lost device).
func (m *Module) reset2FA(ctx context.Context, caller *identity.Principal, id string) error {
	target, err := getUser(ctx, m.pool, id)
	if err != nil {
		return err
	}
	if !canGrant(caller, target.RolePermissions) {
		return errExceedsPrivileges()
	}
	if err := m.repo.reset2FA(ctx, id); err != nil {
		return err
	}
	m.auditUser(ctx, "user.reset_2fa", id, map[string]any{"was_enabled": target.TOTPEnabled})
	return nil
}

// deleteUser deletes an account (sessions and tokens cascade).
func (m *Module) deleteUser(ctx context.Context, caller *identity.Principal, id string) error {
	var target User
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		if err := lockAdminGuard(ctx, tx); err != nil {
			return err
		}
		var err error
		if target, err = getUser(ctx, tx, id); err != nil {
			return err
		}
		if target.ID == caller.UserID {
			return httpx.Conflict("You cannot delete your own account")
		}
		if !canGrant(caller, target.RolePermissions) {
			return errExceedsPrivileges()
		}
		if (adminState{active: target.IsActive, perms: target.RolePermissions}).isAdmin() {
			n, err := countOtherActiveAdmins(ctx, tx, target.ID)
			if err != nil {
				return err
			}
			if n == 0 {
				return errLastAdmin()
			}
		}
		return deleteUser(ctx, tx, id)
	})
	if err != nil {
		return err
	}
	m.auditUser(ctx, "user.delete", id, map[string]any{"username": target.Username, "email": target.Email})
	return nil
}
