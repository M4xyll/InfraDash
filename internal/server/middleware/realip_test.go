package middleware

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/infradash/infradash/internal/server/httpx"
)

func TestResolveClient(t *testing.T) {
	trusted := []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("fd00::/8"),
	}
	tests := []struct {
		name       string
		remote     string
		xff        []string
		xRealIP    string
		xProto     string
		tls        bool
		wantIP     string
		wantScheme string
	}{
		{name: "direct client", remote: "203.0.113.7:5555", wantIP: "203.0.113.7", wantScheme: "http"},
		{name: "direct tls", remote: "203.0.113.7:5555", tls: true, wantIP: "203.0.113.7", wantScheme: "https"},
		{name: "untrusted peer spoofs xff", remote: "203.0.113.7:5555", xff: []string{"1.2.3.4"}, wantIP: "203.0.113.7", wantScheme: "http"},
		{name: "untrusted peer spoofs x-real-ip", remote: "203.0.113.7:5555", xRealIP: "1.2.3.4", wantIP: "203.0.113.7", wantScheme: "http"},
		{name: "untrusted peer spoofs proto", remote: "203.0.113.7:5555", xProto: "https", wantIP: "203.0.113.7", wantScheme: "http"},
		{name: "trusted proxy", remote: "10.0.0.2:4000", xff: []string{"198.51.100.9"}, xProto: "https", wantIP: "198.51.100.9", wantScheme: "https"},
		{name: "client prepends spoofed hop", remote: "10.0.0.2:4000", xff: []string{"1.2.3.4, 198.51.100.9"}, wantIP: "198.51.100.9", wantScheme: "http"},
		{name: "chain of trusted proxies", remote: "10.0.0.2:4000", xff: []string{"198.51.100.9, 10.1.1.1, 10.2.2.2"}, wantIP: "198.51.100.9", wantScheme: "http"},
		{name: "multiple xff headers", remote: "10.0.0.2:4000", xff: []string{"1.2.3.4", "198.51.100.9, 10.1.1.1"}, wantIP: "198.51.100.9", wantScheme: "http"},
		{name: "all hops trusted", remote: "10.0.0.2:4000", xff: []string{"10.9.9.9, 10.1.1.1"}, wantIP: "10.9.9.9", wantScheme: "http"},
		{name: "garbage left of client", remote: "10.0.0.2:4000", xff: []string{"not-an-ip, 198.51.100.9"}, wantIP: "198.51.100.9", wantScheme: "http"},
		{name: "garbage as last hop", remote: "10.0.0.2:4000", xff: []string{"198.51.100.9, garbage"}, wantIP: "10.0.0.2", wantScheme: "http"},
		{name: "garbage after trusted hop", remote: "10.0.0.2:4000", xff: []string{"garbage, 10.1.1.1"}, wantIP: "10.1.1.1", wantScheme: "http"},
		{name: "hop with port", remote: "10.0.0.2:4000", xff: []string{"198.51.100.9:1234"}, wantIP: "198.51.100.9", wantScheme: "http"},
		{name: "ipv6 hop with port", remote: "10.0.0.2:4000", xff: []string{"[2001:db8::1]:443"}, wantIP: "2001:db8::1", wantScheme: "http"},
		{name: "x-real-ip fallback", remote: "10.0.0.2:4000", xRealIP: "198.51.100.9", wantIP: "198.51.100.9", wantScheme: "http"},
		{name: "xff wins over x-real-ip", remote: "10.0.0.2:4000", xff: []string{"198.51.100.9"}, xRealIP: "1.2.3.4", wantIP: "198.51.100.9", wantScheme: "http"},
		{name: "invalid x-real-ip", remote: "10.0.0.2:4000", xRealIP: "nope", wantIP: "10.0.0.2", wantScheme: "http"},
		{name: "ipv6 trusted proxy", remote: "[fd00::5]:4000", xff: []string{"2001:db8::7"}, wantIP: "2001:db8::7", wantScheme: "http"},
		{name: "ipv4-mapped peer", remote: "[::ffff:10.0.0.2]:4000", xff: []string{"198.51.100.9"}, wantIP: "198.51.100.9", wantScheme: "http"},
		{name: "proto list uses first", remote: "10.0.0.2:4000", xProto: "https, http", wantIP: "10.0.0.2", wantScheme: "https"},
		{name: "proto garbage ignored", remote: "10.0.0.2:4000", xProto: "javascript", wantIP: "10.0.0.2", wantScheme: "http"},
		{name: "proto downgrade by trusted proxy", remote: "10.0.0.2:4000", tls: true, xProto: "http", wantIP: "10.0.0.2", wantScheme: "http"},
		{name: "unparseable remote", remote: "@", xff: []string{"198.51.100.9"}, wantIP: "", wantScheme: "http"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = tt.remote
			for _, v := range tt.xff {
				r.Header.Add("X-Forwarded-For", v)
			}
			if tt.xRealIP != "" {
				r.Header.Set("X-Real-IP", tt.xRealIP)
			}
			if tt.xProto != "" {
				r.Header.Set("X-Forwarded-Proto", tt.xProto)
			}
			if tt.tls {
				r.TLS = &tls.ConnectionState{}
			}
			ip, scheme := resolveClient(r, trusted)
			gotIP := ""
			if ip.IsValid() {
				gotIP = ip.String()
			}
			if gotIP != tt.wantIP || scheme != tt.wantScheme {
				t.Fatalf("got (%q, %q), want (%q, %q)", gotIP, scheme, tt.wantIP, tt.wantScheme)
			}
		})
	}
}

func TestWalkForwardedForBoundsHops(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	values := []string{"198.51.100.9"}
	for range maxForwardedHops + 5 {
		values = append(values, "10.1.1.1")
	}
	ip, ok := walkForwardedFor(values, trusted)
	if !ok || ip.String() != "10.1.1.1" {
		t.Fatalf("expected walk to stop at the hop limit, got %v %v", ip, ok)
	}
}

func TestRealIPMiddlewareStoresContext(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	var gotIP, gotScheme string
	h := RealIP(trusted)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotIP = httpx.ClientIPString(r.Context())
		gotScheme = httpx.Scheme(r)
	}))
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("X-Forwarded-For", "192.0.2.10")
	r.Header.Set("X-Forwarded-Proto", "https")
	h.ServeHTTP(httptest.NewRecorder(), r)
	if gotIP != "192.0.2.10" || gotScheme != "https" {
		t.Fatalf("got ip=%q scheme=%q", gotIP, gotScheme)
	}
}
