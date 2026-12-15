package users

import (
	"strings"

	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

// Field limits.
const (
	maxRoleNameLength        = 64
	maxRoleDescriptionLength = 512
	maxTokenNameLength       = 64
	minTokenExpiryDays       = 1
	maxTokenExpiryDays       = 3650
)

// normalize trims the identity fields and lower-cases the email.
func (in *createUserRequest) normalize() {
	in.Email = auth.NormalizeEmail(in.Email)
	in.Username = strings.TrimSpace(in.Username)
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	in.RoleID = strings.TrimSpace(in.RoleID)
}

func (in *createUserRequest) validate() error {
	v := httpx.NewValidator()
	auth.ValidateEmail(v, "email", in.Email)
	auth.ValidateUsername(v, "username", in.Username)
	auth.ValidateDisplayName(v, "display_name", in.DisplayName)
	if err := auth.CheckPasswordPolicy(in.Password, in.Username, in.Email); err != nil {
		v.Add("password", err.Error())
	}
	v.Required("role_id", in.RoleID)
	v.UUID("role_id", in.RoleID, true)
	return v.Err()
}

func trimPtr(p *string) {
	if p != nil {
		*p = strings.TrimSpace(*p)
	}
}

func (in *updateUserRequest) normalize() {
	if in.Email != nil {
		e := auth.NormalizeEmail(*in.Email)
		in.Email = &e
	}
	trimPtr(in.Username)
	trimPtr(in.DisplayName)
	trimPtr(in.RoleID)
	trimPtr(in.Locale)
}

func (in *updateUserRequest) validate() error {
	v := httpx.NewValidator()
	if in.Email != nil {
		auth.ValidateEmail(v, "email", *in.Email)
	}
	if in.Username != nil {
		auth.ValidateUsername(v, "username", *in.Username)
	}
	if in.DisplayName != nil {
		auth.ValidateDisplayName(v, "display_name", *in.DisplayName)
	}
	if in.RoleID != nil {
		v.Required("role_id", *in.RoleID)
		v.UUID("role_id", *in.RoleID, true)
	}
	if in.Locale != nil {
		auth.ValidateLocale(v, "locale", *in.Locale)
	}
	return v.Err()
}

// changedFields lists the fields present in the patch (for the audit log).
func (in *updateUserRequest) changedFields() []string {
	out := []string{}
	add := func(set bool, name string) {
		if set {
			out = append(out, name)
		}
	}
	add(in.Email != nil, "email")
	add(in.Username != nil, "username")
	add(in.DisplayName != nil, "display_name")
	add(in.RoleID != nil, "role_id")
	add(in.IsActive != nil, "is_active")
	add(in.Locale != nil, "locale")
	return out
}

// normalizePermissions validates permission keys and returns them
// de-duplicated in input order; "*" absorbs everything else.
func normalizePermissions(v *httpx.Validator, field string, perms []string) []string {
	seen := make(map[string]bool, len(perms))
	out := make([]string, 0, len(perms))
	for _, p := range perms {
		p = strings.TrimSpace(p)
		if !identity.IsValidPermission(p) {
			v.Add(field, "contains an unknown permission: "+truncate(p, 64))
			return nil
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	if seen[identity.PermAll] {
		return []string{identity.PermAll}
	}
	return out
}

// validateRole checks a role create (full=true) or patch request and returns
// the normalised permissions (nil when not provided).
func (in *roleRequest) validate(full bool) ([]string, error) {
	v := httpx.NewValidator()
	trimPtr(in.Name)
	trimPtr(in.Description)
	if full {
		v.Check(in.Name != nil, "name", "is required")
		v.Check(in.Permissions != nil, "permissions", "is required")
		if in.Description == nil {
			empty := ""
			in.Description = &empty
		}
	}
	if in.Name != nil {
		v.Required("name", *in.Name)
		v.MaxLen("name", *in.Name, maxRoleNameLength)
		v.NoControlChars("name", *in.Name, false)
	}
	if in.Description != nil {
		v.MaxLen("description", *in.Description, maxRoleDescriptionLength)
		v.NoControlChars("description", *in.Description, true)
	}
	var perms []string
	if in.Permissions != nil {
		perms = normalizePermissions(v, "permissions", *in.Permissions)
	}
	return perms, v.Err()
}

// validate checks a token request and returns the permissions to grant
// (kiosk tokens are forced to overview:read).
func (in *createTokenRequest) validate() ([]string, error) {
	v := httpx.NewValidator()
	in.Name = strings.TrimSpace(in.Name)
	v.Required("name", in.Name)
	v.MaxLen("name", in.Name, maxTokenNameLength)
	v.NoControlChars("name", in.Name, false)
	v.OneOf("kind", in.Kind, auth.TokenKindAPI, auth.TokenKindKiosk)
	if in.ExpiresInDays != nil {
		v.IntBetween("expires_in_days", *in.ExpiresInDays, minTokenExpiryDays, maxTokenExpiryDays)
	}
	var perms []string
	if in.Kind == auth.TokenKindKiosk {
		perms = []string{identity.PermOverviewRead}
	} else {
		perms = normalizePermissions(v, "permissions", in.Permissions)
		v.Check(len(in.Permissions) > 0, "permissions", "must contain at least one permission")
	}
	return perms, v.Err()
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
