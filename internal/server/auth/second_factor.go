package auth

import (
	"context"
	"fmt"
)

// Second-factor methods recorded in audit metadata.
const (
	mfaMethodNone     = "none"
	mfaMethodTOTP     = "totp"
	mfaMethodRecovery = "recovery_code"
)

// secondFactorResult is the outcome of checking a 2FA code.
type secondFactorResult struct {
	ok           bool
	method       string
	recoveryLeft int // remaining recovery codes (recovery method only)
}

// verifySecondFactor checks code as a TOTP code (6 digits) or as a recovery
// code ("xxxx-xxxx-xx", consumed on success).
func (s *Service) verifySecondFactor(ctx context.Context, c *credentials, code string) (secondFactorResult, error) {
	code = normalizeOTPInput(code)
	if isDigits(code, totpDigits) {
		ok, err := s.verifyTOTPCode(c.UserID, c.TOTPSecretEnc, code)
		return secondFactorResult{ok: ok, method: mfaMethodTOTP}, err
	}
	if canon, ok := normalizeRecoveryCode(code); ok {
		left, ok, err := s.repo.consumeRecoveryCode(ctx, c.UserID, hashRecoveryCode(canon))
		return secondFactorResult{ok: ok, method: mfaMethodRecovery, recoveryLeft: left}, err
	}
	return secondFactorResult{}, nil
}

// verifyTOTPCode decrypts the user's secret and validates code, rejecting a
// code whose time step was already accepted for this user.
func (s *Service) verifyTOTPCode(userID string, secretEnc []byte, code string) (bool, error) {
	if len(secretEnc) == 0 {
		return false, nil
	}
	secret, err := s.box.Decrypt(secretEnc, totpAAD(userID))
	if err != nil {
		return false, fmt.Errorf("auth: decrypt totp secret: %w", err)
	}
	now := s.now()
	step, ok := matchTOTP(string(secret), code, now)
	if !ok {
		return false, nil
	}
	return s.replay.Accept(userID, step, now), nil
}
