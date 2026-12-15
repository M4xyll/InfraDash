// Package endpoint validates how the agent reaches the InfraDash server: the
// server base URL and the optional TLS leaf-certificate pin. It is shared by
// the config validation and the HTTP transport so both apply the same rules.
package endpoint

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// ErrInvalid is wrapped by every validation error of this package.
var ErrInvalid = errors.New("invalid server endpoint")

// maxURLLen bounds the server URL (it is stored in the config and the state).
const maxURLLen = 2048

// NormalizeServerURL validates raw and returns it as
// "scheme://host[:port][/prefix]" without a trailing slash, so API paths can be
// appended directly. https is required; plain http is accepted only when
// allowHTTP is true (tls.insecure_http / --insecure-http). Credentials, query
// strings and fragments are refused: they would leak into logs or be replayed.
func NormalizeServerURL(raw string, allowHTTP bool) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("%w: server URL is required", ErrInvalid)
	}
	if len(raw) > maxURLLen {
		return "", fmt.Errorf("%w: server URL is too long", ErrInvalid)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%w: server URL is not a valid URL", ErrInvalid)
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !allowHTTP {
			return "", fmt.Errorf("%w: plain http:// is refused (use https://, or allow it explicitly with insecure_http / --insecure-http)", ErrInvalid)
		}
	default:
		return "", fmt.Errorf("%w: server URL must start with https://", ErrInvalid)
	}
	if u.Hostname() == "" {
		return "", fmt.Errorf("%w: server URL has no host", ErrInvalid)
	}
	if u.User != nil {
		return "", fmt.Errorf("%w: server URL must not contain credentials", ErrInvalid)
	}
	if u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" || u.ForceQuery {
		return "", fmt.Errorf("%w: server URL must not contain a query or fragment", ErrInvalid)
	}
	if port := u.Port(); port != "" && !validPort(port) {
		return "", fmt.Errorf("%w: server URL has an invalid port", ErrInvalid)
	}
	out := url.URL{Scheme: u.Scheme, Host: strings.ToLower(u.Host), Path: strings.TrimRight(u.Path, "/")}
	if u.RawPath != "" {
		out.RawPath = strings.TrimRight(u.RawPath, "/")
	}
	return out.String(), nil
}

// validPort reports whether p is a decimal TCP port in 1..65535.
func validPort(p string) bool {
	if len(p) > 5 {
		return false
	}
	n := 0
	for _, r := range p {
		if r < '0' || r > '9' {
			return false
		}
		n = n*10 + int(r-'0')
	}
	return n >= 1 && n <= 65535
}

// IsHTTP reports whether a normalized URL uses plain http.
func IsHTTP(normalized string) bool { return strings.HasPrefix(normalized, "http://") }
