package middleware

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/M4xyll/InfraDash/internal/server/config"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

func serveSecurityHeaders(cfg *config.Config, r *http.Request) http.Header {
	rec := httptest.NewRecorder()
	SecurityHeaders(cfg)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})).ServeHTTP(rec, r)
	return rec.Header()
}

func TestSecurityHeadersStatic(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Host = "dash.lan:8080"
	h := serveSecurityHeaders(&config.Config{}, r)

	want := map[string]string{
		"X-Content-Type-Options":       "nosniff",
		"Referrer-Policy":              "no-referrer",
		"X-Frame-Options":              "DENY",
		"Permissions-Policy":           "camera=(), microphone=(), geolocation=(), payment=(), usb=()",
		"Cross-Origin-Opener-Policy":   "same-origin",
		"Cross-Origin-Resource-Policy": "same-origin",
	}
	for k, v := range want {
		if got := h.Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	csp := h.Get("Content-Security-Policy")
	for _, d := range []string{
		"default-src 'self'", "script-src 'self'", "style-src 'self' 'unsafe-inline'",
		"img-src 'self' data: blob:", "font-src 'self' data:",
		"connect-src 'self' https://api.github.com ws://dash.lan:8080",
		"worker-src 'self' blob:", "frame-ancestors 'none'", "base-uri 'self'",
		"form-action 'self'", "object-src 'none'",
	} {
		if !strings.Contains(csp, d) {
			t.Errorf("CSP %q misses %q", csp, d)
		}
	}
	if h.Get("Strict-Transport-Security") != "" {
		t.Error("HSTS must not be sent over plain HTTP")
	}
}

func TestSecurityHeadersHSTSAndPublicURL(t *testing.T) {
	cfg := &config.Config{PublicURL: "https://dash.example.com"}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Host = "10.0.0.5:8080"
	r = r.WithContext(httpx.WithScheme(r.Context(), "https"))
	h := serveSecurityHeaders(cfg, r)
	if h.Get("Strict-Transport-Security") != "max-age=63072000; includeSubDomains" {
		t.Fatalf("HSTS missing behind https proxy: %q", h.Get("Strict-Transport-Security"))
	}
	if csp := h.Get("Content-Security-Policy"); !strings.Contains(csp, "connect-src 'self' https://api.github.com wss://10.0.0.5:8080 wss://dash.example.com;") {
		t.Fatalf("unexpected connect-src in %q", csp)
	}

	r = httptest.NewRequest(http.MethodGet, "/", nil)
	r.TLS = &tls.ConnectionState{}
	if serveSecurityHeaders(&config.Config{TLSCert: "c", TLSKey: "k"}, r).Get("Strict-Transport-Security") == "" {
		t.Fatal("HSTS missing with built-in TLS")
	}
}

func TestSecurityHeadersRejectsHostileHost(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Host = "evil.test;script-src"
	csp := serveSecurityHeaders(&config.Config{}, r).Get("Content-Security-Policy")
	if strings.Contains(csp, "evil") || !strings.Contains(csp, "connect-src 'self' https://api.github.com;") {
		t.Fatalf("hostile host leaked into CSP: %q", csp)
	}
}

func TestSafeCSPHost(t *testing.T) {
	ok := []string{"localhost", "dash.example.com", "dash.example.com:8443", "10.0.0.1:80", "[::1]:8080", "[2001:db8::1]"}
	bad := []string{"", "a b", "a;b", "a'b", "[::1", "[zz]:80", "host:0", "host:99999", "host:x", "[::1]x"}
	for _, h := range ok {
		if !safeCSPHost(h) {
			t.Errorf("safeCSPHost(%q) = false", h)
		}
	}
	for _, h := range bad {
		if safeCSPHost(h) {
			t.Errorf("safeCSPHost(%q) = true", h)
		}
	}
}
