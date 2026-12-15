package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
	"github.com/infradash/infradash/internal/server/secrets"
)

// pendingSessionTTL bounds the life of a session waiting for its 2FA code.
const pendingSessionTTL = 10 * time.Minute

// touchInterval throttles last_seen_at / last_used_at writes.
const touchInterval = time.Minute

const maxUserAgentLen = 512

// sessionAlive reports whether a session is within both its absolute and its
// idle expiry.
func sessionAlive(rec *sessionRecord, now time.Time, idle time.Duration) bool {
	return now.Before(rec.ExpiresAt) && now.Before(rec.LastSeenAt.Add(idle))
}

// needsTouch reports whether the last activity stamp is stale enough to update.
func needsTouch(last *time.Time, now time.Time) bool {
	return last == nil || now.Sub(*last) >= touchInterval
}

// isBase62 reports whether s has exactly n base62 characters.
func isBase62(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return true
}

// validSessionToken rejects malformed cookie values before any hashing or DB access.
func validSessionToken(token string) bool { return isBase62(token, sessionTokenLen) }

// sessionPrincipal resolves a session cookie value to a principal.
func (s *Service) sessionPrincipal(ctx context.Context, token string) (*identity.Principal, *sessionState) {
	if !validSessionToken(token) {
		return nil, nil
	}
	hash := secrets.HashToken(token)
	rec, err := s.creds.lookupSession(ctx, hash)
	if err != nil {
		if !errors.Is(err, errNotFound) {
			s.log.ErrorContext(ctx, "auth: session lookup failed", "err", err)
		}
		return nil, nil
	}
	now := s.now()
	if !rec.Owner.IsActive || !sessionAlive(rec, now, s.idleTimeout()) {
		return nil, nil
	}
	if needsTouch(&rec.LastSeenAt, now) {
		tctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		if err := s.creds.touchSession(tctx, rec.ID, now); err != nil {
			s.log.WarnContext(ctx, "auth: session touch failed", "err", err)
		}
		cancel()
	}
	perms := clonePerms(rec.Owner.RolePermissions)
	if rec.MFAPending {
		// Until the second factor is verified the session grants nothing,
		// even on routes that only check permissions.
		perms = []string{}
	}
	p := &identity.Principal{
		UserID:       rec.Owner.UserID,
		Username:     rec.Owner.Username,
		DisplayName:  rec.Owner.DisplayName,
		RoleName:     rec.Owner.RoleName,
		Permissions:  perms,
		AuthMethod:   identity.MethodSession,
		SessionID:    rec.ID,
		MFAPending:   rec.MFAPending,
		MustSetup2FA: !rec.MFAPending && s.require2FA() && !rec.Owner.TOTPEnabled,
	}
	return p, &sessionState{tokenHash: hash, csrfToken: rec.CSRFToken, expiresAt: rec.ExpiresAt.UTC()}
}

// newSessionFor describes a session for userID opened by request r.
func (s *Service) newSessionFor(r *http.Request, userID string, pending bool) newSession {
	now := s.now()
	exp := now.Add(s.maxSessionAge())
	if pending {
		if p := now.Add(pendingSessionTTL); p.Before(exp) {
			exp = p
		}
	}
	return newSession{
		UserID:     userID,
		MFAPending: pending,
		IP:         clientIP(r.Context()),
		UserAgent:  sanitizeUserAgent(r.UserAgent()),
		ExpiresAt:  exp,
	}
}

// openSession creates a session for userID and, in the same transaction,
// deletes the session the request currently carries (rotation: a login or a
// completed 2FA always yields a brand-new token).
func (s *Service) openSession(ctx context.Context, r *http.Request, userID string, pending bool) (issuedSession, error) {
	ns := s.newSessionFor(r, userID, pending)
	var out issuedSession
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if old := requestSessionHash(r); old != nil {
			if err := deleteSessionByHash(ctx, tx, old); err != nil {
				return err
			}
		}
		var err error
		out, err = insertSession(ctx, tx, ns)
		return err
	})
	return out, err
}

// requestSessionHash returns the hash of a well-formed session cookie, or nil.
func requestSessionHash(r *http.Request) []byte {
	if st := sessionStateFrom(r.Context()); st != nil {
		return st.tokenHash
	}
	c, err := r.Cookie(SessionCookieName)
	if err != nil || !validSessionToken(c.Value) {
		return nil
	}
	return secrets.HashToken(c.Value)
}

// clientIP returns the resolved client IP without IPv6 zone (inet rejects it).
func clientIP(ctx context.Context) string {
	ip := httpx.ClientIP(ctx)
	if !ip.IsValid() {
		return ""
	}
	return ip.WithZone("").String()
}

// sanitizeUserAgent bounds and cleans the User-Agent stored with a session.
func sanitizeUserAgent(ua string) string {
	ua = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == utf8.RuneError {
			return -1
		}
		return r
	}, ua)
	if len(ua) > maxUserAgentLen {
		ua = ua[:maxUserAgentLen]
		for !utf8.ValidString(ua) {
			ua = ua[:len(ua)-1]
		}
	}
	return ua
}

func clonePerms(p []string) []string {
	out := make([]string, len(p))
	copy(out, p)
	return out
}
