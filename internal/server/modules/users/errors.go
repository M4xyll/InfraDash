package users

import (
	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

// mapUserConflict turns unique violations on users into explicit 409s.
func mapUserConflict(err error) error {
	if err == nil || !db.IsUniqueViolation(err) {
		return err
	}
	switch db.ConstraintName(err) {
	case "users_email_key":
		return httpx.Conflict("This email address is already in use").WithCause(err)
	case "users_username_key":
		return httpx.Conflict("This username is already taken").WithCause(err)
	}
	return err
}

// mapRoleConflict turns unique/foreign-key violations on roles into 409s.
func mapRoleConflict(err error) error {
	switch {
	case err == nil:
		return nil
	case db.IsUniqueViolation(err) && db.ConstraintName(err) == "roles_name_key":
		return httpx.Conflict("A role with this name already exists").WithCause(err)
	case db.IsForeignKeyViolation(err):
		return httpx.Conflict("The role is still assigned to users").WithCause(err)
	}
	return err
}
