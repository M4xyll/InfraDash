package auth

import (
	"net/http"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
	"github.com/infradash/infradash/internal/server/settings"
)

func errTOTPAlreadyEnabled() *httpx.Error {
	return httpx.Conflict("Two-factor authentication is already enabled")
}

// handleTOTPSetup serves POST /auth/2fa/setup: generates a new secret, stored
// encrypted and pending until /auth/2fa/enable confirms a first code.
func (s *Service) handleTOTPSetup(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := identity.FromContext(ctx)
	c, err := s.repo.credentialsByID(ctx, p.UserID)
	if err != nil {
		return err
	}
	if c.TOTPEnabled {
		return errTOTPAlreadyEnabled()
	}
	secret, url, err := newTOTPKey(s.settings.String(settings.InstanceName), c.Username)
	if err != nil {
		return err
	}
	enc, err := s.box.Encrypt([]byte(secret), totpAAD(c.UserID))
	if err != nil {
		return err
	}
	ok, err := s.repo.setPendingTOTPSecret(ctx, c.UserID, enc)
	if err != nil {
		return err
	}
	if !ok {
		return errTOTPAlreadyEnabled()
	}
	s.auditSelf(ctx, action2FASetup, c.UserID, false, nil)
	httpx.OK(w, TOTPSetupResponse{Secret: secret, OTPAuthURL: url})
	return nil
}

// handleTOTPEnable serves POST /auth/2fa/enable: confirms the pending secret
// with a code and returns the recovery codes (shown once).
func (s *Service) handleTOTPEnable(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := identity.FromContext(ctx)
	var in codeRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	c, err := s.repo.credentialsByID(ctx, p.UserID)
	if err != nil {
		return err
	}
	if c.TOTPEnabled {
		return errTOTPAlreadyEnabled()
	}
	if len(c.TOTPSecretEnc) == 0 {
		return httpx.Conflict("Start the two-factor setup first")
	}
	ok, err := s.verifyTOTPCode(c.UserID, c.TOTPSecretEnc, normalizeOTPInput(in.Code))
	if err != nil {
		return err
	}
	if !ok {
		return httpx.FieldError("code", "Invalid verification code")
	}
	codes, hashes, err := generateRecoveryCodes(recoveryCodeCount)
	if err != nil {
		return err
	}
	enabled, err := s.repo.enableTOTP(ctx, c.UserID, hashes)
	if err != nil {
		return err
	}
	if !enabled {
		return errTOTPAlreadyEnabled()
	}
	s.auditSelf(ctx, action2FAEnabled, c.UserID, false, nil)
	httpx.OK(w, RecoveryCodesResponse{RecoveryCodes: codes})
	return nil
}

// disable2FARequest is the body of POST /auth/2fa/disable.
type disable2FARequest struct {
	Password string `json:"password"`
	Code     string `json:"code"`
}

// handleTOTPDisable serves POST /auth/2fa/disable. Both the password and a
// current code (TOTP or recovery) are required.
func (s *Service) handleTOTPDisable(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := identity.FromContext(ctx)
	var in disable2FARequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	v := httpx.NewValidator()
	v.Check(in.Password != "", "password", "is required")
	v.Required("code", in.Code)
	if err := v.Err(); err != nil {
		return err
	}
	c, err := s.repo.credentialsByID(ctx, p.UserID)
	if err != nil {
		return err
	}
	if !c.TOTPEnabled {
		return httpx.Conflict("Two-factor authentication is not enabled")
	}
	if err := s.checkSensitivePassword(ctx, c, in.Password, "password", action2FADisabled); err != nil {
		return err
	}
	res, err := s.verifySecondFactor(ctx, c, in.Code)
	if err != nil {
		return err
	}
	if !res.ok {
		if _, _, err := s.repo.recordLoginFailure(ctx, c.UserID, s.now()); err != nil {
			return err
		}
		s.auditSelf(ctx, action2FADisabled, c.UserID, true, map[string]any{"reason": reasonBad2FACode})
		return httpx.FieldError("code", "Invalid verification code")
	}
	if err := s.repo.disableTOTP(ctx, c.UserID); err != nil {
		return err
	}
	s.replay.Forget(c.UserID)
	s.auditSelf(ctx, action2FADisabled, c.UserID, false, map[string]any{"verified_with": res.method})
	httpx.NoContent(w)
	return nil
}
