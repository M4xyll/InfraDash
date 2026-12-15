// Package identity defines the authenticated Principal carried in request
// contexts, the permission catalog and the authorization middlewares used by
// every module's route table. It has no database dependency so that any package
// (auth, audit, modules) can import it without cycles.
package identity

import (
	"context"
	"net/http"

	"github.com/infradash/infradash/internal/server/httpx"
)

// Authentication methods.
const (
	MethodSession  = "session"
	MethodAPIToken = "api_token"
)

// Principal is the authenticated caller.
type Principal struct {
	UserID      string
	Username    string
	DisplayName string
	RoleName    string
	// Permissions are the effective permissions: the role's permissions for a
	// session, the intersection of the token's and the owner's for API tokens.
	Permissions []string
	AuthMethod  string // MethodSession | MethodAPIToken
	SessionID   string // public session id (sessions only)
	TokenID     string // API token id (tokens only)
	TokenKind   string // "api" | "kiosk" (tokens only)
	// MFAPending is true between password verification and TOTP verification.
	MFAPending bool
	// MustSetup2FA is true when 2FA is mandatory and the user has not enabled it.
	MustSetup2FA bool
}

// Has reports whether the principal holds perm ("*" grants everything).
func (p *Principal) Has(perm string) bool {
	if p == nil {
		return false
	}
	for _, x := range p.Permissions {
		if x == PermAll || x == perm {
			return true
		}
	}
	return false
}

// HasAll reports whether the principal holds every permission.
func (p *Principal) HasAll(perms ...string) bool {
	for _, perm := range perms {
		if !p.Has(perm) {
			return false
		}
	}
	return true
}

// HasAny reports whether the principal holds at least one permission.
func (p *Principal) HasAny(perms ...string) bool {
	for _, perm := range perms {
		if p.Has(perm) {
			return true
		}
	}
	return false
}

// IsSession reports whether the principal authenticated with a session cookie.
func (p *Principal) IsSession() bool { return p != nil && p.AuthMethod == MethodSession }

// ActorType returns the audit actor type.
func (p *Principal) ActorType() string {
	if p == nil {
		return "anonymous"
	}
	if p.AuthMethod == MethodAPIToken {
		return "api_token"
	}
	return "user"
}

// ActorID returns the audit actor id (token id for API tokens, else user id).
func (p *Principal) ActorID() string {
	if p == nil {
		return ""
	}
	if p.AuthMethod == MethodAPIToken {
		return p.TokenID
	}
	return p.UserID
}

// ActorLabel returns a human label for audit logs.
func (p *Principal) ActorLabel() string {
	if p == nil {
		return ""
	}
	if p.AuthMethod == MethodAPIToken {
		return p.Username + " (token)"
	}
	return p.Username
}

type ctxKey struct{}

// WithPrincipal stores p in ctx.
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

// FromContext returns the principal or nil.
func FromContext(ctx context.Context) *Principal {
	p, _ := ctx.Value(ctxKey{}).(*Principal)
	return p
}

// RequireAuth rejects requests without a fully authenticated principal.
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := FromContext(r.Context())
		switch {
		case p == nil:
			httpx.WriteError(w, r, httpx.Unauthorized(""))
		case p.MFAPending:
			httpx.WriteError(w, r, httpx.NewError(http.StatusUnauthorized, httpx.CodeMFARequired, "Two-factor verification required"))
		default:
			next.ServeHTTP(w, r)
		}
	})
}

// Require returns a middleware enforcing that the principal holds ALL perms.
func Require(perms ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := FromContext(r.Context())
			if p == nil {
				httpx.WriteError(w, r, httpx.Unauthorized(""))
				return
			}
			if !p.HasAll(perms...) {
				httpx.WriteError(w, r, httpx.Forbidden(""))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireAny returns a middleware enforcing that the principal holds at least
// one of perms.
func RequireAny(perms ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := FromContext(r.Context())
			if p == nil {
				httpx.WriteError(w, r, httpx.Unauthorized(""))
				return
			}
			if !p.HasAny(perms...) {
				httpx.WriteError(w, r, httpx.Forbidden(""))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireSession rejects API-token callers (e.g. creating tokens, changing passwords).
func RequireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p := FromContext(r.Context()); p == nil || !p.IsSession() {
			httpx.WriteError(w, r, httpx.Forbidden("This action requires an interactive session"))
			return
		}
		next.ServeHTTP(w, r)
	})
}
