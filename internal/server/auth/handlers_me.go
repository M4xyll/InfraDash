package auth

import (
	"net/http"
	"strings"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

// handleGetMe serves GET /auth/me.
func (s *Service) handleGetMe(w http.ResponseWriter, r *http.Request) error {
	me, err := s.meForPrincipal(r.Context(), identity.FromContext(r.Context()))
	if err != nil {
		return err
	}
	httpx.OK(w, me)
	return nil
}

// updateMeRequest is the body of PATCH /auth/me.
type updateMeRequest struct {
	DisplayName *string `json:"display_name"`
	Locale      *string `json:"locale"`
}

// handlePatchMe serves PATCH /auth/me (own display name and locale).
func (s *Service) handlePatchMe(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := identity.FromContext(ctx)
	var in updateMeRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	v := httpx.NewValidator()
	changed := []string{}
	if in.DisplayName != nil {
		name := strings.TrimSpace(*in.DisplayName)
		in.DisplayName = &name
		ValidateDisplayName(v, "display_name", name)
		changed = append(changed, "display_name")
	}
	if in.Locale != nil {
		ValidateLocale(v, "locale", *in.Locale)
		changed = append(changed, "locale")
	}
	if err := v.Err(); err != nil {
		return err
	}
	if len(changed) > 0 {
		if err := s.repo.updateProfile(ctx, p.UserID, in.DisplayName, in.Locale); err != nil {
			return err
		}
		s.auditSelf(ctx, actionProfileUpdated, p.UserID, false, map[string]any{"fields": changed})
	}
	me, err := s.meForPrincipal(ctx, p)
	if err != nil {
		return err
	}
	httpx.OK(w, me)
	return nil
}

// changePasswordRequest is the body of POST /auth/password.
type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// handleChangePassword serves POST /auth/password. Every other session of
// the user is revoked; the current one stays signed in.
func (s *Service) handleChangePassword(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := identity.FromContext(ctx)
	var in changePasswordRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	v := httpx.NewValidator()
	v.Check(in.CurrentPassword != "", "current_password", "is required")
	v.Check(in.NewPassword != "", "new_password", "is required")
	if err := v.Err(); err != nil {
		return err
	}
	c, err := s.repo.credentialsByID(ctx, p.UserID)
	if err != nil {
		return err
	}
	if err := s.checkSensitivePassword(ctx, c, in.CurrentPassword, "current_password", actionPasswordChanged); err != nil {
		return err
	}
	if err := CheckPasswordPolicy(in.NewPassword, c.Username, c.Email); err != nil {
		return httpx.FieldError("new_password", err.Error())
	}
	if in.NewPassword == in.CurrentPassword {
		return httpx.FieldError("new_password", "must differ from the current password")
	}
	hash, err := s.passwords.Hash(ctx, in.NewPassword)
	if err != nil {
		return err
	}
	if err := s.repo.changePassword(ctx, c.UserID, hash); err != nil {
		return err
	}
	revoked, err := s.RevokeUserSessions(ctx, c.UserID, p.SessionID)
	if err != nil {
		return err
	}
	s.auditSelf(ctx, actionPasswordChanged, c.UserID, false, map[string]any{"sessions_revoked": revoked})
	httpx.NoContent(w)
	return nil
}
