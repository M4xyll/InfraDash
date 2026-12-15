package auth

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

// loginRequest is the body of POST /auth/login.
type loginRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

// handleLogin serves POST /auth/login.
func (s *Service) handleLogin(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	var in loginRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	in.Login = strings.TrimSpace(in.Login)
	v := httpx.NewValidator()
	v.Required("login", in.Login)
	v.Check(in.Password != "", "password", "is required")
	if err := v.Err(); err != nil {
		return err
	}

	res, err := s.checkPassword(ctx, in.Login, in.Password)
	if err != nil {
		return err
	}
	if res.reason != "" {
		userID, username := "", ""
		meta := map[string]any{}
		if res.creds != nil {
			userID, username = res.creds.UserID, res.creds.Username
		}
		if res.lockedUntil != nil {
			meta["locked_until"] = res.lockedUntil
		}
		s.auditLoginFailure(ctx, userID, username, res.reason, meta)
		return errInvalidCredentials
	}

	c := res.creds
	if c.TOTPEnabled {
		// Password accepted; the lockout counter is only reset once the
		// second factor is verified, so TOTP guessing stays bounded.
		sess, err := s.openSession(ctx, r, c.UserID, true)
		if err != nil {
			return err
		}
		s.setSessionCookie(w, sess)
		// Recorded so a correct password followed by failed codes (a leaked
		// password) is visible in the audit log.
		s.audit.Log(ctx, audit.Entry{Action: actionMFAChallenge, TargetType: "user", TargetID: c.UserID,
			Actor: anonymousActor, Metadata: map[string]any{"username": c.Username}})
		httpx.OK(w, LoginResponse{MFARequired: true, Me: nil})
		return nil
	}
	me, err := s.completeLogin(w, r, c, map[string]any{"mfa": mfaMethodNone})
	if err != nil {
		return err
	}
	httpx.OK(w, LoginResponse{MFARequired: false, Me: me})
	return nil
}

// codeRequest is the body of POST /auth/2fa/verify and /auth/2fa/enable.
type codeRequest struct {
	Code string `json:"code"`
}

// errSignInAgain ends a pending 2FA verification.
var errSignInAgain = httpx.Unauthorized("Two-factor verification failed, please sign in again")

// handleVerify2FA serves POST /auth/2fa/verify for MFA-pending sessions.
func (s *Service) handleVerify2FA(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	p := identity.FromContext(ctx)
	st := sessionStateFrom(ctx)
	if p == nil || !p.IsSession() || st == nil {
		return httpx.Unauthorized("")
	}
	if !p.MFAPending {
		return httpx.Conflict("Two-factor verification is not pending for this session")
	}
	var in codeRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	c, err := s.repo.credentialsByID(ctx, p.UserID)
	if errors.Is(err, errNotFound) {
		return s.endPendingSession(w, r, st, p.SessionID)
	}
	if err != nil {
		return err
	}
	now := s.now()
	if reason := pendingBlockReason(c, now); reason != "" {
		s.auditLoginFailure(ctx, c.UserID, c.Username, reason, map[string]any{"stage": "2fa"})
		return s.endPendingSession(w, r, st, p.SessionID)
	}

	res, err := s.verifySecondFactor(ctx, c, in.Code)
	if err != nil {
		return err
	}
	if !res.ok {
		_, until, err := s.repo.recordLoginFailure(ctx, c.UserID, now)
		if err != nil {
			return err
		}
		n := s.mfaFails.Fail(p.SessionID, now)
		meta := map[string]any{"stage": "2fa", "attempt": n}
		if until != nil {
			meta["locked_until"] = until
		}
		s.auditLoginFailure(ctx, c.UserID, c.Username, reasonBad2FACode, meta)
		if n >= maxMFAAttempts || until != nil {
			return s.endPendingSession(w, r, st, p.SessionID)
		}
		return httpx.FieldError("code", "Invalid verification code")
	}

	s.mfaFails.Reset(p.SessionID)
	meta := map[string]any{"mfa": res.method}
	if res.method == mfaMethodRecovery {
		meta["recovery_codes_left"] = res.recoveryLeft
	}
	me, err := s.completeLogin(w, r, c, meta)
	if err != nil {
		return err
	}
	httpx.OK(w, me)
	return nil
}

// pendingBlockReason tells why a pending 2FA session may no longer complete.
func pendingBlockReason(c *credentials, now time.Time) string {
	switch {
	case !c.IsActive:
		return reasonInactive
	case isLocked(c.LockedUntil, now):
		return reasonLocked
	case !c.TOTPEnabled:
		return reasonNo2FA
	}
	return ""
}

// endPendingSession destroys a pending session and asks the client to sign
// in again.
func (s *Service) endPendingSession(w http.ResponseWriter, r *http.Request, st *sessionState, sessionID string) error {
	if err := deleteSessionByHash(r.Context(), s.pool, st.tokenHash); err != nil {
		return err
	}
	s.mfaFails.Reset(sessionID)
	s.clearSessionCookie(w)
	return errSignInAgain
}

// handleLogout serves POST /auth/logout. It always succeeds and clears the
// cookie, even when the session had already expired.
func (s *Service) handleLogout(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	if _, bearer := bearerToken(r); bearer {
		// API tokens are revoked through DELETE /tokens/{id}; never touch the
		// cookie session of a bearer request.
		httpx.NoContent(w)
		return nil
	}
	if hash := requestSessionHash(r); hash != nil {
		if err := deleteSessionByHash(ctx, s.pool, hash); err != nil {
			return err
		}
	}
	if p := identity.FromContext(ctx); p != nil && p.IsSession() {
		s.mfaFails.Reset(p.SessionID)
		s.audit.Log(ctx, audit.Entry{Action: actionLogout, TargetType: "session", TargetID: p.SessionID})
	}
	s.clearSessionCookie(w)
	httpx.NoContent(w)
	return nil
}
