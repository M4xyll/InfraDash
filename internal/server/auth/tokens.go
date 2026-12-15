package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/infradash/infradash/internal/server/identity"
	"github.com/infradash/infradash/internal/server/secrets"
)

// apiTokenRandomLen is the number of base62 characters after "idt_"
// (secrets.NewToken).
const apiTokenRandomLen = 40

// bearerToken extracts the credentials of an "Authorization: Bearer ..."
// header. ok is true whenever the Bearer scheme is used, even with an empty or
// malformed token: a bearer request never falls back to the session cookie.
// Other schemes (e.g. Basic added by a reverse proxy) are ignored.
func bearerToken(r *http.Request) (token string, ok bool) {
	h := r.Header.Get("Authorization")
	scheme, rest, _ := strings.Cut(strings.TrimSpace(h), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	return strings.TrimSpace(rest), true
}

// validAPITokenFormat rejects anything that is not "idt_" + 40 base62 chars.
func validAPITokenFormat(token string) bool {
	rest, ok := strings.CutPrefix(token, APITokenPrefix)
	return ok && isBase62(rest, apiTokenRandomLen)
}

// tokenUsable reports whether a token may authenticate at time now.
func tokenUsable(rec *tokenRecord, now time.Time) bool {
	return rec.RevokedAt == nil &&
		(rec.ExpiresAt == nil || now.Before(*rec.ExpiresAt)) &&
		rec.Owner.IsActive
}

// tokenPermissions returns the effective permissions of a token: what it was
// granted, limited to what its owner's role still grants. Kiosk tokens can
// never hold more than overview:read.
func tokenPermissions(rec *tokenRecord) []string {
	granted := rec.Permissions
	if rec.Kind == TokenKindKiosk {
		granted = []string{identity.PermOverviewRead}
	}
	return identity.Intersect(clonePerms(granted), rec.Owner.RolePermissions)
}

// tokenPrincipal resolves a bearer token to a principal.
func (s *Service) tokenPrincipal(ctx context.Context, token string) *identity.Principal {
	if !validAPITokenFormat(token) {
		return nil
	}
	rec, err := s.creds.lookupAPIToken(ctx, secrets.HashToken(token))
	if err != nil {
		if !errors.Is(err, errNotFound) {
			s.log.ErrorContext(ctx, "auth: api token lookup failed", "err", err)
		}
		return nil
	}
	now := s.now()
	if !tokenUsable(rec, now) {
		return nil
	}
	if needsTouch(rec.LastUsedAt, now) {
		tctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		if err := s.creds.touchAPIToken(tctx, rec.ID, clientIP(ctx), now); err != nil {
			s.log.WarnContext(ctx, "auth: api token touch failed", "err", err)
		}
		cancel()
	}
	return &identity.Principal{
		UserID:      rec.Owner.UserID,
		Username:    rec.Owner.Username,
		DisplayName: rec.Owner.DisplayName,
		RoleName:    rec.Owner.RoleName,
		Permissions: tokenPermissions(rec),
		AuthMethod:  identity.MethodAPIToken,
		TokenID:     rec.ID,
		TokenKind:   rec.Kind,
	}
}
