package middleware

import (
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"github.com/infradash/infradash/internal/server/httpx"
)

// maxForwardedHops bounds the X-Forwarded-For walk; real proxy chains are
// short and the header is attacker-controlled on its left side.
const maxForwardedHops = 32

// RealIP resolves the client IP and the effective scheme of each request and
// stores them with httpx.WithClientIP / httpx.WithScheme.
//
// The client IP is the TCP peer address unless that peer is a trusted proxy
// (inside one of the trusted prefixes, INFRADASH_TRUSTED_PROXIES). Only then is
// X-Forwarded-For walked from the right, skipping trusted hops, and the first
// untrusted address taken; X-Real-IP is the fallback when X-Forwarded-For is
// absent. Headers sent by untrusted peers are ignored entirely, so clients
// cannot spoof their address to evade rate limits or forge audit entries.
//
// The scheme is "https" for TLS connections, else "http", overridden by
// X-Forwarded-Proto only when the peer is a trusted proxy. X-Forwarded-Host
// is deliberately not honoured: proxies must preserve the Host header.
func RealIP(trusted []netip.Prefix) func(http.Handler) http.Handler {
	trusted = slices.Clone(trusted)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip, scheme := resolveClient(r, trusted)
			ctx := httpx.WithScheme(r.Context(), scheme)
			if ip.IsValid() {
				ctx = httpx.WithClientIP(ctx, ip)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// resolveClient implements the RealIP rules (pure function, unit tested).
func resolveClient(r *http.Request, trusted []netip.Prefix) (netip.Addr, string) {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	peer, ok := parseHost(r.RemoteAddr)
	if !ok || !isTrusted(peer, trusted) {
		return peer, scheme
	}

	client := peer
	if xff := r.Header.Values("X-Forwarded-For"); len(xff) > 0 {
		if ip, ok := walkForwardedFor(xff, trusted); ok {
			client = ip
		}
	} else if ip, ok := parseHost(r.Header.Get("X-Real-IP")); ok {
		client = ip
	}
	if p := forwardedProto(r.Header.Get("X-Forwarded-Proto")); p != "" {
		scheme = p
	}
	return client, scheme
}

// walkForwardedFor scans the X-Forwarded-For hops from the right (the hops
// appended by our own proxies) and returns the first untrusted address. When
// every hop is trusted it returns the leftmost one (an internal client). The
// walk stops at the first malformed hop: anything left of it was supplied by
// an unknown party and cannot be trusted.
func walkForwardedFor(values []string, trusted []netip.Prefix) (netip.Addr, bool) {
	var last netip.Addr
	hops := 0
	for i := len(values) - 1; i >= 0; i-- {
		rest := values[i]
		for {
			var hop string
			if idx := strings.LastIndexByte(rest, ','); idx >= 0 {
				hop, rest = rest[idx+1:], rest[:idx]
			} else {
				hop, rest = rest, ""
			}
			hops++
			ip, ok := parseHost(hop)
			if !ok || hops > maxForwardedHops {
				return last, last.IsValid()
			}
			if !isTrusted(ip, trusted) {
				return ip, true
			}
			last = ip
			if rest == "" {
				break
			}
		}
	}
	return last, last.IsValid()
}

// parseHost parses "ip", "ip:port" or "[ipv6]:port", normalising IPv4-mapped
// IPv6 addresses and dropping zones.
func parseHost(s string) (netip.Addr, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return netip.Addr{}, false
	}
	ip, err := netip.ParseAddr(s)
	if err != nil {
		ap, err := netip.ParseAddrPort(s)
		if err != nil {
			return netip.Addr{}, false
		}
		ip = ap.Addr()
	}
	return ip.Unmap().WithZone(""), true
}

func isTrusted(ip netip.Addr, trusted []netip.Prefix) bool {
	for _, p := range trusted {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// forwardedProto returns the first X-Forwarded-Proto value when it is http or
// https (the edge proxy's view of the client connection), else "".
func forwardedProto(v string) string {
	if i := strings.IndexByte(v, ','); i >= 0 {
		v = v[:i]
	}
	switch v = strings.ToLower(strings.TrimSpace(v)); v {
	case "http", "https":
		return v
	default:
		return ""
	}
}
