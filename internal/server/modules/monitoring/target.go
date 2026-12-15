package monitoring

import (
	"errors"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

const (
	maxHostnameLen = 253
	maxURLLen      = 2048
)

// blockedHostnames are well-known DNS names of cloud metadata services.
var blockedHostnames = map[string]bool{
	"metadata.google.internal": true,
	"metadata.goog":            true,
}

// normalizeHostTarget validates the target of an icmp/tcp monitor: a bare
// hostname or IP literal (no scheme, port, brackets or zone). It returns the
// canonical form (lower-cased hostname, canonical IP).
func normalizeHostTarget(target string) (string, error) {
	t := strings.TrimSpace(target)
	if t == "" {
		return "", errors.New("is required")
	}
	if ip, err := netip.ParseAddr(t); err == nil {
		if ip.Zone() != "" {
			return "", errors.New("must not contain an IPv6 zone")
		}
		if r := blockedAddrReason(ip); r != "" {
			return "", errors.New("is not allowed: " + r)
		}
		return ip.Unmap().String(), nil
	}
	h, err := normalizeHostname(t)
	if err != nil {
		return "", errors.New("must be a hostname or an IP address")
	}
	if blockedHostnames[strings.TrimSuffix(h, ".")] {
		return "", errors.New("is not allowed: cloud metadata service")
	}
	return h, nil
}

// normalizeHostname validates an RFC 1123 hostname (underscores tolerated
// for internal DNS). The last label must not be all-numeric: that rejects
// alternative IPv4 spellings ("2130706433", "0x7f.1", "1.2.3.4.") which
// resolvers may interpret differently from our validation.
func normalizeHostname(h string) (string, error) {
	h = strings.ToLower(h)
	if len(h) == 0 || len(h) > maxHostnameLen {
		return "", errors.New("invalid hostname length")
	}
	labels := strings.Split(strings.TrimSuffix(h, "."), ".")
	for _, l := range labels {
		if !validLabel(l) {
			return "", errors.New("invalid hostname label")
		}
	}
	last := labels[len(labels)-1]
	if isAllDigits(last) || strings.HasPrefix(last, "0x") && isHex(last[2:]) {
		return "", errors.New("numeric top-level label")
	}
	return h, nil
}

func validLabel(l string) bool {
	if len(l) == 0 || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
		return false
	}
	for i := 0; i < len(l); i++ {
		c := l[i]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isHex(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// validateHTTPTarget validates the URL of an http monitor (also applied to
// every redirect hop): absolute http(s), no credentials, a valid host that is
// not a forbidden destination, and a valid port.
func validateHTTPTarget(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("is required")
	}
	if len(raw) > maxURLLen {
		return nil, errors.New("is too long")
	}
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() || u.Opaque != "" {
		return nil, errors.New("must be an absolute http(s) URL")
	}
	if err := checkHTTPURL(u); err != nil {
		return nil, err
	}
	return u, nil
}

// checkHTTPURL applies the URL rules to an already parsed URL.
func checkHTTPURL(u *url.URL) error {
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("must be an absolute http(s) URL")
	}
	if u.User != nil {
		return errors.New("must not contain credentials")
	}
	host := u.Hostname()
	if host == "" {
		return errors.New("must contain a host")
	}
	if p := u.Port(); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return errors.New("has an invalid port")
		}
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Zone() != "" {
			return errors.New("must not contain an IPv6 zone")
		}
		if r := blockedAddrReason(ip); r != "" {
			return errors.New("is not allowed: " + r)
		}
		return nil
	}
	h, err := normalizeHostname(host)
	if err != nil {
		return errors.New("has an invalid host")
	}
	if blockedHostnames[strings.TrimSuffix(h, ".")] {
		return errors.New("is not allowed: cloud metadata service")
	}
	return nil
}
