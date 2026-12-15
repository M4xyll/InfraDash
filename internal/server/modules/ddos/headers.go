package ddos

import (
	"fmt"
	"net/http"
	"strings"
)

const (
	maxHeaderLines   = 32
	maxHeaderLineLen = 8 << 10
)

// forbiddenHeaders are managed by the HTTP client; letting users set them
// would allow request smuggling or break the transport.
var forbiddenHeaders = map[string]bool{
	"Host": true, "Content-Length": true, "Transfer-Encoding": true, "Connection": true,
	"Upgrade": true, "Te": true, "Trailer": true, "Keep-Alive": true,
	"Proxy-Authorization": true, "Proxy-Connection": true, "Expect": true,
}

// parseHeaderLines parses "Name: value" lines (blank lines and lines starting
// with '#' ignored). Errors cite the line number, never the content: values
// are secrets.
func parseHeaderLines(s string) (http.Header, error) {
	h := http.Header{}
	count := 0
	for i, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		n := i + 1
		if len(line) > maxHeaderLineLen {
			return nil, fmt.Errorf("headers line %d is too long", n)
		}
		name, value, ok := strings.Cut(line, ":")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if !ok || !isHeaderToken(name) {
			return nil, fmt.Errorf("headers line %d must look like \"Name: value\"", n)
		}
		if strings.IndexFunc(value, func(r rune) bool { return (r < 0x20 && r != '\t') || r == 0x7f }) >= 0 {
			return nil, fmt.Errorf("headers line %d contains invalid characters", n)
		}
		canonical := http.CanonicalHeaderKey(name)
		if forbiddenHeaders[canonical] {
			return nil, fmt.Errorf("headers line %d: %s cannot be set", n, canonical)
		}
		if count++; count > maxHeaderLines {
			return nil, fmt.Errorf("at most %d headers are allowed", maxHeaderLines)
		}
		h.Add(canonical, value)
	}
	return h, nil
}

// isHeaderToken checks an RFC 9110 field name.
func isHeaderToken(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0:
		default:
			return false
		}
	}
	return true
}
