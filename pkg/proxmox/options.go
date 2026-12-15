package proxmox

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Defaults applied by New.
const (
	// DefaultTimeout bounds every HTTP request when Options.Timeout is zero.
	DefaultTimeout = 10 * time.Second
	// DefaultUserAgent is sent when Options.UserAgent is empty.
	DefaultUserAgent = "infradash-proxmox-client/1"

	apiPrefix = "/api2/json"
)

// Options configures a Client.
//
// Exactly one TLS mode applies to https endpoints, in this order of precedence:
//  1. FingerprintSHA256: only a leaf certificate with this SHA-256 fingerprint is
//     accepted (chain and host name are not checked: Proxmox nodes use self-signed
//     certificates by default). VerifyTLS and InsecureSkipVerify are ignored.
//  2. VerifyTLS: standard verification against the system roots.
//  3. InsecureSkipVerify: no verification at all (explicit and dangerous).
//
// Setting none of them is refused by New.
type Options struct {
	// BaseURL of the API, e.g. "https://127.0.0.1:8006". A trailing "/api2/json"
	// is accepted and stripped. Plain http is only allowed for loopback hosts.
	BaseURL string
	// TokenID is the API token identifier: "user@realm!tokenname".
	TokenID string
	// TokenSecret is the API token secret. It is never logged nor included in errors.
	TokenSecret string
	// VerifyTLS enables standard certificate verification (system roots).
	VerifyTLS bool
	// FingerprintSHA256 pins the leaf certificate: 64 hex digits, colons optional,
	// case-insensitive.
	FingerprintSHA256 string
	// InsecureSkipVerify disables every TLS check. Explicit and dangerous: only
	// meant for lab setups where neither pinning nor a trusted CA is possible.
	InsecureSkipVerify bool
	// Timeout bounds each HTTP request (default DefaultTimeout).
	Timeout time.Duration
	// UserAgent overrides DefaultUserAgent.
	UserAgent string
	// HTTPClient replaces the internally built client (tests, custom dialers). Its
	// transport is used as-is, so the TLS settings above are NOT applied to it;
	// redirects are still disabled and Timeout applies when the client has none.
	HTTPClient *http.Client
}

// tlsMode is the TLS verification strategy derived from Options.
type tlsMode int

const (
	tlsModePlainHTTP tlsMode = iota // http:// loopback endpoint, no TLS
	tlsModePinned
	tlsModeVerify
	tlsModeInsecure
)

// String redacts the secret so Options can be printed safely.
func (o Options) String() string {
	return fmt.Sprintf("proxmox.Options{BaseURL:%q TokenID:%q TokenSecret:%s VerifyTLS:%t FingerprintSHA256:%q InsecureSkipVerify:%t Timeout:%s}",
		o.BaseURL, o.TokenID, redactedMarker(o.TokenSecret), o.VerifyTLS, o.FingerprintSHA256, o.InsecureSkipVerify, o.Timeout)
}

// GoString redacts the secret for %#v.
func (o Options) GoString() string { return o.String() }

// LogValue implements slog.LogValuer without the secret.
func (o Options) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("base_url", o.BaseURL),
		slog.String("token_id", o.TokenID),
		slog.String("token_secret", redactedMarker(o.TokenSecret)),
		slog.Bool("verify_tls", o.VerifyTLS),
		slog.Bool("pinned", o.FingerprintSHA256 != ""),
		slog.Bool("insecure_skip_verify", o.InsecureSkipVerify),
	)
}

func redactedMarker(secret string) string {
	if secret == "" {
		return `""`
	}
	return "[REDACTED]"
}

// PVE identifiers: user "name@realm" (name may not contain whitespace, ':', '/'),
// realm and token names start with a letter.
var tokenIDPattern = regexp.MustCompile(`^[^\s:/@!=]{1,64}@[A-Za-z][A-Za-z0-9._-]{0,63}![A-Za-z][A-Za-z0-9._-]{0,63}$`)

// ValidateTokenID reports whether id has the "user@realm!tokenname" format.
func ValidateTokenID(id string) error {
	if !tokenIDPattern.MatchString(id) {
		return fmt.Errorf("%w: token id must have the form user@realm!tokenname", ErrInvalidOptions)
	}
	return nil
}

func validateTokenSecret(secret string) error {
	if secret == "" {
		return fmt.Errorf("%w: token secret is required", ErrInvalidOptions)
	}
	if len(secret) > 256 {
		return fmt.Errorf("%w: token secret is too long", ErrInvalidOptions)
	}
	for _, r := range secret {
		// Printable ASCII without spaces: anything else could break the header.
		if r <= ' ' || r > '~' {
			return fmt.Errorf("%w: token secret contains invalid characters", ErrInvalidOptions)
		}
	}
	return nil
}

// normalizeBaseURL validates the endpoint and returns it as
// "scheme://host[:port][/prefix]" without trailing slash nor "/api2/json".
func normalizeBaseURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("%w: base URL is required", ErrInvalidOptions)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: base URL is not a valid URL", ErrInvalidOptions)
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return nil, fmt.Errorf("%w: base URL scheme must be https", ErrInvalidOptions)
	}
	if u.Hostname() == "" {
		return nil, fmt.Errorf("%w: base URL has no host", ErrInvalidOptions)
	}
	if u.User != nil {
		return nil, fmt.Errorf("%w: base URL must not contain credentials", ErrInvalidOptions)
	}
	if u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return nil, fmt.Errorf("%w: base URL must not contain a query or fragment", ErrInvalidOptions)
	}
	if u.Scheme == "http" && !isLoopbackHost(u.Hostname()) {
		return nil, fmt.Errorf("%w: plain http is only allowed for loopback hosts", ErrInvalidOptions)
	}
	path := strings.TrimRight(u.Path, "/")
	path = strings.TrimSuffix(path, apiPrefix)
	return &url.URL{Scheme: u.Scheme, Host: u.Host, Path: strings.TrimRight(path, "/")}, nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// resolveTLSMode applies the precedence documented on Options.
func resolveTLSMode(scheme string, o Options) (tlsMode, error) {
	switch {
	case scheme == "http":
		return tlsModePlainHTTP, nil
	case o.FingerprintSHA256 != "":
		return tlsModePinned, nil
	case o.VerifyTLS:
		return tlsModeVerify, nil
	case o.InsecureSkipVerify:
		return tlsModeInsecure, nil
	default:
		return 0, fmt.Errorf("%w: set FingerprintSHA256 or VerifyTLS (InsecureSkipVerify must be explicit)", ErrInvalidOptions)
	}
}
