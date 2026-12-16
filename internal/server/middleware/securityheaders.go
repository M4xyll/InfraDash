package middleware

import (
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/M4xyll/InfraDash/internal/server/config"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// The Content-Security-Policy of the SPA, split around connect-src which is
// completed per request (see connectSources). No inline scripts, no
// third-party origins besides the read-only GitHub API used by the update
// check: the SPA self-hosts every asset (fonts included) so it also works
// air-gapped.
var (
	cspHead = strings.Join([]string{
		"default-src 'self'",
		"script-src 'self'",
		"style-src 'self' 'unsafe-inline'",
		"img-src 'self' data: blob:",
		"font-src 'self' data:",
	}, "; ") + "; connect-src "
	cspTail = "; " + strings.Join([]string{
		"worker-src 'self' blob:",
		"frame-ancestors 'none'",
		"base-uri 'self'",
		"form-action 'self'",
		"object-src 'none'",
	}, "; ")
)

// SecurityHeaders sets the browser hardening headers on every response.
//
// connect-src: CSP Level 3 makes 'self' match same-host ws:/wss: URLs, but
// older engines (Safari < 15.4 notably) did not, so the WebSocket origin of the
// request host and of INFRADASH_PUBLIC_URL are listed explicitly as well.
//
// Strict-Transport-Security is only sent when the server terminates TLS or the
// effective scheme (resolved by RealIP) is https.
func SecurityHeaders(cfg *config.Config) func(http.Handler) http.Handler {
	var publicWS string
	if o, ok := normalizeOrigin(cfg.PublicURL); ok {
		publicWS = websocketOrigin(o)
	}
	tls := cfg.TLSEnabled()
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("Content-Security-Policy", buildCSP(connectSources(r, publicWS)))
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Referrer-Policy", "no-referrer")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
			h.Set("Cross-Origin-Opener-Policy", "same-origin")
			h.Set("Cross-Origin-Resource-Policy", "same-origin")
			if tls || httpx.Scheme(r) == "https" {
				h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
			}
			next.ServeHTTP(w, r)
		})
	}
}

func buildCSP(connect []string) string {
	return cspHead + strings.Join(connect, " ") + cspTail
}

// updateCheckSource lets the SPA ask api.github.com for the latest release of
// the update check (CORS-enabled, unauthenticated GET). The SPA only reads the
// release metadata; nothing else is ever sent to GitHub.
const updateCheckSource = "https://api.github.com"

// connectSources returns 'self', the GitHub origin used by the update check,
// and the ws(s) origins of the request host and of the public URL. The Host
// header only reaches the policy after strict validation so it can never
// inject CSP syntax.
func connectSources(r *http.Request, publicWS string) []string {
	out := []string{"'self'", updateCheckSource}
	if safeCSPHost(r.Host) {
		if o, ok := normalizeOrigin(httpx.Scheme(r) + "://" + r.Host); ok {
			out = append(out, websocketOrigin(o))
		}
	}
	if publicWS != "" && !slices.Contains(out, publicWS) {
		out = append(out, publicWS)
	}
	return out
}

// websocketOrigin maps a normalised http(s) origin to its ws(s) counterpart.
func websocketOrigin(origin string) string {
	if rest, ok := strings.CutPrefix(origin, "https://"); ok {
		return "wss://" + rest
	}
	return "ws://" + strings.TrimPrefix(origin, "http://")
}

// safeCSPHost accepts "hostname[:port]", "ipv4[:port]" and "[ipv6][:port]"
// made only of characters that cannot alter a CSP directive.
func safeCSPHost(host string) bool {
	if host == "" || len(host) > 255 {
		return false
	}
	name, port := host, ""
	if strings.HasPrefix(host, "[") {
		end := strings.IndexByte(host, ']')
		if end < 0 {
			return false
		}
		if _, err := netip.ParseAddr(host[1:end]); err != nil {
			return false
		}
		name, port = "", host[end+1:]
		if port != "" && !strings.HasPrefix(port, ":") {
			return false
		}
		port = strings.TrimPrefix(port, ":")
	} else if i := strings.LastIndexByte(host, ':'); i >= 0 {
		name, port = host[:i], host[i+1:]
	}
	if port != "" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return false
		}
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '.') {
			return false
		}
	}
	return true
}
