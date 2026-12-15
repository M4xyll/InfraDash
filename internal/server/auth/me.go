package auth

import (
	"context"
	"errors"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

// meForSession builds the Me of a session that was just opened (login,
// 2FA verification, setup).
func (s *Service) meForSession(u User, sess issuedSession) *Me {
	exp := sess.ExpiresAt
	return &Me{
		User:             u,
		Permissions:      clonePerms(u.RolePermissions),
		CSRFToken:        sess.CSRFToken,
		SessionExpiresAt: &exp,
		AuthMethod:       identity.MethodSession,
		MustSetup2FA:     s.require2FA() && !u.TOTPEnabled,
	}
}

// meForPrincipal builds the Me of the current caller. API-token callers get
// an empty CSRF token and a null session expiry.
func (s *Service) meForPrincipal(ctx context.Context, p *identity.Principal) (*Me, error) {
	if p == nil {
		return nil, httpx.Unauthorized("")
	}
	u, err := userByID(ctx, s.pool, p.UserID)
	if errors.Is(err, errNotFound) {
		return nil, httpx.Unauthorized("")
	}
	if err != nil {
		return nil, err
	}
	me := &Me{
		User:         u,
		Permissions:  clonePerms(p.Permissions),
		AuthMethod:   p.AuthMethod,
		MustSetup2FA: p.MustSetup2FA,
	}
	if p.IsSession() {
		if st := sessionStateFrom(ctx); st != nil {
			exp := st.expiresAt
			me.CSRFToken = st.csrfToken
			me.SessionExpiresAt = &exp
		}
	}
	return me, nil
}
