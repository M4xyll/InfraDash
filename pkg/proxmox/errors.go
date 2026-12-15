package proxmox

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode"
)

// Sentinel errors, usable with errors.Is.
var (
	// ErrInvalidOptions is wrapped by every configuration error returned by New.
	ErrInvalidOptions = errors.New("proxmox: invalid options")
	// ErrInvalidArgument is wrapped when a method argument (node name, vmid,
	// resource type...) is rejected before any request is sent.
	ErrInvalidArgument = errors.New("proxmox: invalid argument")
	// ErrResponseTooLarge is returned when a response exceeds MaxResponseBytes.
	ErrResponseTooLarge = errors.New("proxmox: response too large")
	// ErrFingerprintMismatch is matched by FingerprintMismatchError.
	ErrFingerprintMismatch = errors.New("proxmox: TLS certificate fingerprint mismatch")
)

// APIError is a non-2xx answer from the Proxmox API. It carries the HTTP status
// and the API path, never request headers or credentials.
type APIError struct {
	Method     string
	Path       string // API path relative to /api2/json, without query string
	StatusCode int
	// Message is the server explanation (Proxmox puts it in the HTTP reason
	// phrase and/or the JSON body), sanitized and redacted.
	Message string
}

// Error implements error.
func (e *APIError) Error() string {
	msg := e.Message
	if msg == "" {
		msg = http.StatusText(e.StatusCode)
	}
	return fmt.Sprintf("proxmox: %s %s: HTTP %d: %s", e.Method, e.Path, e.StatusCode, msg)
}

// FingerprintMismatchError reports that the server certificate does not match
// the pinned fingerprint. Got is the presented fingerprint (public information,
// shown so administrators can update a legitimately renewed certificate).
type FingerprintMismatchError struct {
	Got string
}

// Error implements error.
func (e *FingerprintMismatchError) Error() string {
	if e.Got == "" {
		return ErrFingerprintMismatch.Error() + ": no certificate presented"
	}
	return ErrFingerprintMismatch.Error() + ": server presented " + e.Got
}

// Is makes errors.Is(err, ErrFingerprintMismatch) work.
func (e *FingerprintMismatchError) Is(target error) bool { return target == ErrFingerprintMismatch }

// StatusCode returns the HTTP status of an APIError in err's chain, or 0.
func StatusCode(err error) int {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.StatusCode
	}
	return 0
}

// IsNotFound reports whether err is an HTTP 404 from the API.
func IsNotFound(err error) bool { return StatusCode(err) == http.StatusNotFound }

// IsAuthError reports whether err is an authentication (401) or permission
// (403) failure.
func IsAuthError(err error) bool {
	code := StatusCode(err)
	return code == http.StatusUnauthorized || code == http.StatusForbidden
}

const maxMessageLen = 512

// redactor scrubs credentials out of server-provided text before it can end up
// in an error string (a misbehaving proxy could echo request headers).
type redactor struct {
	needles []string
}

func newRedactor(tokenID, secret string) redactor {
	var needles []string
	for _, s := range []string{secret, tokenID} {
		if s != "" {
			needles = append(needles, s)
		}
	}
	return redactor{needles: needles}
}

// clean redacts credentials, removes control characters and bounds the length.
func (r redactor) clean(s string) string {
	for _, n := range r.needles {
		s = strings.ReplaceAll(s, n, "[REDACTED]")
	}
	s = strings.Map(func(c rune) rune {
		if unicode.IsControl(c) {
			return ' '
		}
		return c
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > maxMessageLen {
		s = strings.ToValidUTF8(s[:maxMessageLen], "") + "…"
	}
	return s
}

// RequestError is a failure to complete a request (network, TLS, timeout,
// truncated body). Unwrap exposes the cause so errors.Is works with
// context.DeadlineExceeded or ErrFingerprintMismatch.
type RequestError struct {
	Path  string
	msg   string
	cause error
}

// Error implements error.
func (e *RequestError) Error() string { return "proxmox: GET " + e.Path + ": " + e.msg }

// Unwrap returns the underlying cause.
func (e *RequestError) Unwrap() error { return e.cause }
