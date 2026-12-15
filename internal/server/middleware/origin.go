package middleware

import (
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/infradash/infradash/internal/server/config"
	"github.com/infradash/infradash/internal/server/httpx"
)

// DevOrigins are the Vite dev-server origins trusted when INFRADASH_DEV=true.
var DevOrigins = []string{"http://localhost:5173", "http://127.0.0.1:5173"}

// OriginPolicy decides whether a browser request may change state (or open a
// WebSocket). It complements the synchronizer CSRF token of the auth package
// with a check browsers cannot be tricked into bypassing: the Origin header.
type OriginPolicy struct {
	trusted []string // normalised "scheme://host[:port]"
}

// NewOriginPolicy trusts the origin of INFRADASH_PUBLIC_URL (plus the Vite
// dev-server origins in dev mode). A request's own effective origin (scheme
// resolved by RealIP + Host header) is always trusted.
func NewOriginPolicy(cfg *config.Config) *OriginPolicy {
	p := &OriginPolicy{}
	add := func(raw string) {
		if o, ok := normalizeOrigin(raw); ok && !slices.Contains(p.trusted, o) {
			p.trusted = append(p.trusted, o)
		}
	}
	if cfg.PublicURL != "" {
		add(cfg.PublicURL)
	}
	if cfg.Dev {
		for _, o := range DevOrigins {
			add(o)
		}
	}
	return p
}

// TrustedOrigins returns the configured trusted origins (excluding the
// per-request same-origin rule).
func (p *OriginPolicy) TrustedOrigins() []string { return slices.Clone(p.trusted) }

// Allowed reports whether r passes the cross-origin rules:
//   - "Sec-Fetch-Site: cross-site" is always rejected;
//   - a present Origin must equal a trusted origin or the request's own
//     effective origin ("null" and malformed values are rejected);
//   - a missing Origin is allowed (non-browser clients, which carry bearer
//     tokens or the CSRF token anyway).
func (p *OriginPolicy) Allowed(r *http.Request) bool {
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") {
		return false
	}
	raw := r.Header.Get("Origin")
	if raw == "" {
		return true
	}
	origin, ok := normalizeOrigin(raw)
	if !ok {
		return false
	}
	if slices.Contains(p.trusted, origin) {
		return true
	}
	self, ok := normalizeOrigin(httpx.Scheme(r) + "://" + r.Host)
	return ok && origin == self
}

// SchemeMismatch reports whether the Origin of r only differs from the
// request's own origin by its scheme: the typical symptom of a TLS-terminating
// reverse proxy that is not listed in INFRADASH_TRUSTED_PROXIES (so
// X-Forwarded-Proto is ignored) while INFRADASH_PUBLIC_URL is unset.
func (p *OriginPolicy) SchemeMismatch(r *http.Request) bool {
	origin, ok := normalizeOrigin(r.Header.Get("Origin"))
	if !ok {
		return false
	}
	_, host, _ := strings.Cut(origin, "://")
	self, ok := normalizeOrigin(httpx.Scheme(r) + "://" + r.Host)
	if !ok {
		return false
	}
	_, selfHost, _ := strings.Cut(self, "://")
	return host == selfHost && origin != self
}

// OriginCheck rejects state-changing requests (POST, PUT, PATCH, DELETE) that
// fail the OriginPolicy with 403 forbidden. Mount it on /api/v1.
func OriginCheck(cfg *config.Config) func(http.Handler) http.Handler {
	policy := NewOriginPolicy(cfg)
	var hintOnce sync.Once
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isStateChanging(r.Method) && !policy.Allowed(r) {
				if policy.SchemeMismatch(r) {
					hintOnce.Do(func() {
						slog.Warn("request blocked: its Origin differs from the server URL only by scheme; " +
							"behind a TLS-terminating proxy set INFRADASH_TRUSTED_PROXIES (to honour X-Forwarded-Proto) " +
							"or INFRADASH_PUBLIC_URL")
					})
				}
				httpx.WriteError(w, r, httpx.Forbidden("Cross-origin request blocked"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func isStateChanging(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

// normalizeOrigin canonicalises an http(s) origin: lower-case scheme and host,
// default port removed, no user info, path, query or fragment.
func normalizeOrigin(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return "", false
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	port := u.Port()
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		port = ""
	}
	if port != "" {
		host += ":" + port
	}
	return scheme + "://" + host, true
}
