package auth

import (
	"context"
	"net/http"
	"time"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
	"github.com/infradash/infradash/internal/server/secrets"
)

// sessionState is the per-request session data that is not part of the
// Principal: the token hash (logout/rotation), the CSRF token and the expiry.
type sessionState struct {
	tokenHash []byte
	csrfToken string
	expiresAt time.Time
}

type sessionStateKey struct{}

func withSessionState(ctx context.Context, st *sessionState) context.Context {
	return context.WithValue(ctx, sessionStateKey{}, st)
}

func sessionStateFrom(ctx context.Context) *sessionState {
	st, _ := ctx.Value(sessionStateKey{}).(*sessionState)
	return st
}

// Authenticate resolves the caller's credentials and stores an
// *identity.Principal in the request context when they are valid. It never
// rejects a request by itself: authorization middlewares do.
//
// A Bearer Authorization header takes precedence: when present, the session
// cookie is ignored even if the token is invalid, so a bad token can never be
// silently upgraded to the browser's session.
func (s *Service) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if token, ok := bearerToken(r); ok {
			if p := s.tokenPrincipal(ctx, token); p != nil {
				r = r.WithContext(identity.WithPrincipal(ctx, p))
			}
			next.ServeHTTP(w, r)
			return
		}
		if c, err := r.Cookie(SessionCookieName); err == nil {
			if p, st := s.sessionPrincipal(ctx, c.Value); p != nil {
				ctx = identity.WithPrincipal(ctx, p)
				r = r.WithContext(withSessionState(ctx, st))
			}
		}
		next.ServeHTTP(w, r)
	})
}

// CSRF enforces the synchronizer token on cookie-authenticated requests with
// unsafe methods: X-CSRF-Token must equal the session's CSRF token.
//
// Bearer-token requests are exempt (browsers never attach them
// automatically), as are requests without a principal (nothing to forge) and
// MFA-pending sessions: they carry no authority besides submitting their own
// 2FA code or logging out, and the client cannot know their CSRF token yet
// because /auth/me is refused until 2FA completes.
func (s *Service) CSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := identity.FromContext(r.Context())
		if p == nil || !p.IsSession() || p.MFAPending || isSafeMethod(r.Method) {
			next.ServeHTTP(w, r)
			return
		}
		st := sessionStateFrom(r.Context())
		got := r.Header.Get(CSRFHeaderName)
		if st == nil || got == "" || !secrets.EqualString(got, st.csrfToken) {
			httpx.WriteError(w, r, httpx.Forbidden("Invalid CSRF token"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Enforce2FASetup answers 403 mfa_required to principals that must enable 2FA
// (security.require_2fa) on every route outside the allow-list of
// docs/api.md §1.
func (s *Service) Enforce2FASetup(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := identity.FromContext(r.Context())
		if p != nil && p.MustSetup2FA && !allowedDuring2FASetup(r.Method, r.URL.EscapedPath()) {
			httpx.WriteError(w, r, httpx.NewError(http.StatusForbidden, httpx.CodeMFARequired,
				"Two-factor authentication must be enabled before using this feature"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isSafeMethod(m string) bool {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	}
	return false
}
