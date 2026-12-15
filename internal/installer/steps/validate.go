package steps

import (
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/infradash/infradash/pkg/protocol"
)

// MaxNameLength bounds the optional asset display name.
const MaxNameLength = 128

// tokenBodyLength is the number of base62 characters after the "ide_" prefix.
const tokenBodyLength = 40

// NormalizeServerURL trims whitespace and trailing slashes and validates the
// URL shape (scheme http/https, host present, no credentials, query or
// fragment). The returned value is the canonical base URL used everywhere.
func NormalizeServerURL(raw string) (string, error) {
	s := strings.TrimRight(strings.TrimSpace(raw), "/")
	if s == "" {
		return "", errors.New("server URL is required")
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", errors.New("not a valid URL")
	}
	switch u.Scheme {
	case "https", "http":
	case "":
		return "", errors.New("include the scheme, e.g. https://dash.example.com")
	default:
		return "", fmt.Errorf("unsupported scheme %q (use https)", u.Scheme)
	}
	if u.Host == "" || u.Hostname() == "" {
		return "", errors.New("missing host name")
	}
	if u.User != nil {
		// Credentials in the URL would end up in logs and process listings.
		return "", errors.New("credentials in the URL are not allowed")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return "", errors.New("query strings and fragments are not allowed")
	}
	return s, nil
}

// ValidateServerURL checks the URL and refuses plain HTTP unless allowed.
func ValidateServerURL(raw string, insecureHTTP bool) error {
	s, err := NormalizeServerURL(raw)
	if err != nil {
		return err
	}
	if strings.HasPrefix(s, "http://") && !insecureHTTP {
		return errors.New("plain http:// is refused: use https:// or pass --insecure-http")
	}
	return nil
}

// ValidateEnrollToken checks the "ide_" + 40 base62 characters format.
func ValidateEnrollToken(tok string) error {
	tok = strings.TrimSpace(tok)
	if tok == "" {
		return errors.New("enrollment token is required (create one in the dashboard: Agents → Add agent)")
	}
	if !strings.HasPrefix(tok, protocol.EnrollmentTokenPrefix) {
		return fmt.Errorf("enrollment tokens start with %q", protocol.EnrollmentTokenPrefix)
	}
	body := tok[len(protocol.EnrollmentTokenPrefix):]
	if len(body) != tokenBodyLength {
		return fmt.Errorf("expected %d characters after %q, got %d",
			tokenBodyLength, protocol.EnrollmentTokenPrefix, len(body))
	}
	for _, r := range body {
		if !isBase62(r) {
			return errors.New("token contains invalid characters")
		}
	}
	return nil
}

func isBase62(r rune) bool {
	return (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

// ValidateName checks the optional display name (empty means "use hostname").
func ValidateName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	if !utf8.ValidString(name) {
		return errors.New("name must be valid UTF-8")
	}
	if utf8.RuneCountInString(name) > MaxNameLength {
		return fmt.Errorf("name is too long (max %d characters)", MaxNameLength)
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return errors.New("name must not contain control characters")
		}
	}
	return nil
}

// NormalizeFingerprint accepts a SHA-256 fingerprint in hex, with or without
// colons, any case, and returns 64 lowercase hex characters.
func NormalizeFingerprint(fp string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(fp))
	s = strings.TrimPrefix(s, "sha256:")
	s = strings.ReplaceAll(s, ":", "")
	if len(s) != hex.EncodedLen(32) {
		return "", errors.New("expected a SHA-256 fingerprint (64 hex characters, colons optional)")
	}
	if _, err := hex.DecodeString(s); err != nil {
		return "", errors.New("fingerprint must be hexadecimal")
	}
	return s, nil
}
