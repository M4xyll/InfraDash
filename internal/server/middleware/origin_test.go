package middleware

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/infradash/infradash/internal/server/config"
	"github.com/infradash/infradash/internal/server/httpx"
)

func TestNormalizeOrigin(t *testing.T) {
	tests := []struct {
		in   string
		want string // "" = rejected
	}{
		{"https://Example.COM", "https://example.com"},
		{"https://example.com:443", "https://example.com"},
		{"http://example.com:80", "http://example.com"},
		{"http://example.com:8080", "http://example.com:8080"},
		{"https://example.com/sub/path", "https://example.com"}, // PUBLIC_URL path is dropped
		{"http://[::1]:8080", "http://[::1]:8080"},
		{"http://[2001:DB8::1]", "http://[2001:db8::1]"},
		{"null", ""},
		{"ftp://example.com", ""},
		{"https://user@example.com", ""},
		{"https://example.com?x=1", ""},
		{"", ""},
	}
	for _, tt := range tests {
		got, ok := normalizeOrigin(tt.in)
		if ok != (tt.want != "") || got != tt.want {
			t.Errorf("normalizeOrigin(%q) = %q, %v; want %q", tt.in, got, ok, tt.want)
		}
	}
}

func TestOriginCheck(t *testing.T) {
	cfg := &config.Config{PublicURL: "https://dash.example.com/infradash"}
	tests := []struct {
		name   string
		method string
		host   string
		https  bool
		origin string
		fetch  string
		want   int
	}{
		{name: "safe method never checked", method: http.MethodGet, host: "a", origin: "https://evil.test", want: 200},
		{name: "no origin (curl)", method: http.MethodPost, host: "a", want: 200},
		{name: "public url origin", method: http.MethodPost, host: "internal:8080", origin: "https://dash.example.com", want: 200},
		{name: "same origin", method: http.MethodPatch, host: "10.0.0.5:8080", origin: "http://10.0.0.5:8080", want: 200},
		{name: "same origin https default port", method: http.MethodDelete, host: "dash.lan", https: true, origin: "https://dash.lan:443", want: 200},
		{name: "same host wrong scheme", method: http.MethodPost, host: "dash.lan", origin: "https://dash.lan", want: 403},
		{name: "cross origin", method: http.MethodPost, host: "dash.lan", origin: "https://evil.test", want: 403},
		{name: "null origin", method: http.MethodPut, host: "dash.lan", origin: "null", want: 403},
		{name: "public url host with other port", method: http.MethodPost, host: "x", origin: "https://dash.example.com:8443", want: 403},
		{name: "sec-fetch-site cross-site", method: http.MethodPost, host: "dash.lan", fetch: "cross-site", want: 403},
		{name: "sec-fetch-site same-origin", method: http.MethodPost, host: "dash.lan", origin: "http://dash.lan", fetch: "same-origin", want: 200},
		{name: "dev origin rejected outside dev", method: http.MethodPost, host: "localhost:8080", origin: "http://localhost:5173", want: 403},
	}
	h := OriginCheck(cfg)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(tt.method, "/api/v1/x", nil)
			r.Host = tt.host
			if tt.https {
				r.TLS = &tls.ConnectionState{}
			}
			if tt.origin != "" {
				r.Header.Set("Origin", tt.origin)
			}
			if tt.fetch != "" {
				r.Header.Set("Sec-Fetch-Site", tt.fetch)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

func TestOriginPolicyUsesEffectiveScheme(t *testing.T) {
	p := NewOriginPolicy(&config.Config{})
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r.Host = "dash.example.com"
	r.Header.Set("Origin", "https://dash.example.com")
	if p.Allowed(r) {
		t.Fatal("plain-http request must not accept an https origin")
	}
	r = r.WithContext(httpx.WithScheme(r.Context(), "https"))
	if !p.Allowed(r) {
		t.Fatal("https resolved by a trusted proxy must be honoured")
	}
}

func TestOriginPolicyDevOrigins(t *testing.T) {
	p := NewOriginPolicy(&config.Config{Dev: true})
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r.Host = "localhost:8080"
	r.Header.Set("Origin", "http://localhost:5173")
	if !p.Allowed(r) {
		t.Fatal("dev origin must be trusted in dev mode")
	}
	if got := p.TrustedOrigins(); len(got) != len(DevOrigins) {
		t.Fatalf("TrustedOrigins = %v", got)
	}
}

func TestOriginPolicySchemeMismatch(t *testing.T) {
	p := NewOriginPolicy(&config.Config{})
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r.Host = "dash.example.com"
	r.Header.Set("Origin", "https://dash.example.com")
	if !p.SchemeMismatch(r) {
		t.Fatal("https origin on a plain-http request must be reported as a scheme mismatch")
	}
	r.Header.Set("Origin", "https://evil.test")
	if p.SchemeMismatch(r) {
		t.Fatal("a different host is not a scheme mismatch")
	}
	r.Header.Set("Origin", "http://dash.example.com")
	if p.SchemeMismatch(r) {
		t.Fatal("an identical origin is not a mismatch")
	}
}
