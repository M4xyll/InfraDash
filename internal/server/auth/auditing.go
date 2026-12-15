package auth

import (
	"context"

	"github.com/infradash/infradash/internal/server/audit"
)

// Audit actions written by this package.
const (
	actionSetup           = "auth.setup"
	actionLogin           = "auth.login"
	actionMFAChallenge    = "auth.mfa_challenge"
	actionLogout          = "auth.logout"
	action2FASetup        = "auth.2fa_setup"
	action2FAEnabled      = "auth.2fa_enabled"
	action2FADisabled     = "auth.2fa_disabled"
	actionPasswordChanged = "auth.password_changed"
	actionProfileUpdated  = "auth.profile_updated"
	actionSessionRevoke   = "session.revoke"
)

// Login failure reasons. They are only written to the audit log: clients
// always receive the same generic error.
const (
	reasonBadPassword       = "bad_password"
	reasonLocked            = "locked"
	reasonInactive          = "inactive"
	reasonUnknownUser       = "unknown_user"
	reasonBad2FACode        = "bad_2fa_code"
	reasonNo2FA             = "2fa_not_enabled"
	reasonInvalidSetupToken = "invalid_token"
)

// anonymousActor attributes failed authentication attempts: until they
// succeed, the caller has not proven any identity.
var anonymousActor = &audit.Actor{Type: "anonymous"}

// userActor attributes an entry to a user who just authenticated (no
// Principal is in the context yet).
func userActor(id, username string) *audit.Actor {
	return &audit.Actor{Type: "user", ID: id, Label: username}
}

// auditSelf records an action performed by the current principal on their
// own account.
func (s *Service) auditSelf(ctx context.Context, action, userID string, failed bool, meta map[string]any) {
	s.audit.Log(ctx, audit.Entry{
		Action:     action,
		TargetType: "user",
		TargetID:   userID,
		Failed:     failed,
		Metadata:   meta,
	})
}

// auditLoginFailure records a failed login attempt against userID ("" when
// the account does not exist).
func (s *Service) auditLoginFailure(ctx context.Context, userID, username, reason string, meta map[string]any) {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["reason"] = reason
	e := audit.Entry{Action: actionLogin, Failed: true, Metadata: meta, Actor: anonymousActor}
	if userID != "" {
		e.TargetType, e.TargetID = "user", userID
		meta["username"] = username
	}
	s.audit.Log(ctx, e)
}
