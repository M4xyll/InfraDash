package auth

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/httpx"
)

// errInvalidCredentials is the only failure a login client ever sees.
var errInvalidCredentials = httpx.Unauthorized("Invalid login or password")

// errTooManyFailures answers password-checking endpoints of a signed-in user
// while their account is locked.
var errTooManyFailures = httpx.NewError(http.StatusTooManyRequests, httpx.CodeRateLimited,
	"Too many failed attempts, try again later")

// passwordCheck is the outcome of checking a login/password pair.
type passwordCheck struct {
	creds       *credentials
	reason      string     // "" when the password was accepted
	lockedUntil *time.Time // set when this failure locked the account
}

// checkPassword verifies a login attempt. Exactly one argon2 computation runs
// whatever the outcome, so timing does not reveal whether the account exists
// or is locked.
func (s *Service) checkPassword(ctx context.Context, login, password string) (passwordCheck, error) {
	c, err := s.repo.credentialsByLogin(ctx, login)
	if errors.Is(err, errNotFound) {
		s.passwords.DummyVerify(ctx, password)
		return passwordCheck{reason: reasonUnknownUser}, nil
	}
	if err != nil {
		return passwordCheck{}, err
	}
	now := s.now()
	if isLocked(c.LockedUntil, now) {
		s.passwords.DummyVerify(ctx, password)
		return passwordCheck{creds: c, reason: reasonLocked}, nil
	}
	ok, rehash, err := s.verifyStoredPassword(ctx, c, password)
	if err != nil {
		return passwordCheck{}, err
	}
	if !c.IsActive {
		// Not counted as a failure: the account is disabled anyway.
		return passwordCheck{creds: c, reason: reasonInactive}, nil
	}
	if !ok {
		_, until, err := s.repo.recordLoginFailure(ctx, c.UserID, now)
		if err != nil {
			return passwordCheck{}, err
		}
		return passwordCheck{creds: c, reason: reasonBadPassword, lockedUntil: until}, nil
	}
	if rehash {
		s.upgradeHash(ctx, c.UserID, password)
	}
	return passwordCheck{creds: c}, nil
}

// verifyStoredPassword checks password against the user's stored hash. A
// corrupted hash is logged and treated as a mismatch rather than a 500, which
// would reveal that the account exists.
func (s *Service) verifyStoredPassword(ctx context.Context, c *credentials, password string) (ok, rehash bool, err error) {
	ok, rehash, err = s.passwords.Verify(ctx, password, c.PasswordHash)
	if errors.Is(err, errInvalidHash) {
		s.log.ErrorContext(ctx, "auth: stored password hash is invalid", "user_id", c.UserID)
		return false, false, nil
	}
	return ok, rehash, err
}

// upgradeHash re-hashes a verified password with the current parameters.
func (s *Service) upgradeHash(ctx context.Context, userID, password string) {
	h, err := s.passwords.Hash(ctx, password)
	if err == nil {
		err = s.repo.rehashPassword(ctx, userID, h)
	}
	if err != nil {
		s.log.WarnContext(ctx, "auth: password rehash failed", "user_id", userID, "err", err)
	}
}

// checkSensitivePassword verifies the password of a signed-in user before a
// sensitive change (password change, 2FA disable). Failures count towards the
// account lockout so a stolen session cannot be used to brute-force the
// password; while locked, the check fails with 429. A wrong password returns
// a 422 on field.
func (s *Service) checkSensitivePassword(ctx context.Context, c *credentials, password, field, action string) error {
	if isLocked(c.LockedUntil, s.now()) {
		s.auditSelf(ctx, action, c.UserID, true, map[string]any{"reason": reasonLocked})
		return errTooManyFailures
	}
	ok, _, err := s.verifyStoredPassword(ctx, c, password)
	if err != nil {
		return err
	}
	if !ok {
		if _, _, err := s.repo.recordLoginFailure(ctx, c.UserID, s.now()); err != nil {
			return err
		}
		s.auditSelf(ctx, action, c.UserID, true, map[string]any{"reason": reasonBadPassword})
		return httpx.FieldError(field, "is incorrect")
	}
	return nil
}

// completeLogin finishes a successful authentication: resets the lockout
// counter, opens a rotated full session, sets the cookie and audits.
func (s *Service) completeLogin(w http.ResponseWriter, r *http.Request, c *credentials, meta map[string]any) (*Me, error) {
	ctx := r.Context()
	if err := s.repo.recordLoginSuccess(ctx, c.UserID, s.now()); err != nil {
		return nil, err
	}
	sess, err := s.openSession(ctx, r, c.UserID, false)
	if err != nil {
		return nil, err
	}
	u, err := userByID(ctx, s.pool, c.UserID)
	if err != nil {
		return nil, err
	}
	s.setSessionCookie(w, sess)
	s.audit.Log(ctx, audit.Entry{
		Action:     actionLogin,
		TargetType: "user",
		TargetID:   c.UserID,
		Metadata:   meta,
		Actor:      userActor(c.UserID, c.Username),
	})
	return s.meForSession(u, sess), nil
}
