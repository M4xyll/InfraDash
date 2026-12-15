package transport

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"
)

// Sentinel errors, matched with errors.Is against *APIError and local checks.
var (
	// ErrUnauthorized: the agent or enrollment token is unknown, revoked or
	// expired (HTTP 401). The agent stops reporting and retries slowly.
	ErrUnauthorized = errors.New("unauthorized")
	// ErrPayloadTooLarge: the body exceeds the server limit (HTTP 413, or the
	// local pre-check against protocol.MaxReportBytes).
	ErrPayloadTooLarge = errors.New("payload too large")
	// ErrUnsupportedProtocol: the server does not accept this protocol version
	// (HTTP 426).
	ErrUnsupportedProtocol = errors.New("unsupported protocol version")
	// ErrConflict: the target asset already has an active agent (HTTP 409).
	ErrConflict = errors.New("conflict")
	// ErrRateLimited is matched by *RateLimitedError.
	ErrRateLimited = errors.New("rate limited")
)

// Server error codes the agent recognises (agent-protocol.md §1).
const (
	codeUnauthorized        = "unauthorized"
	codeInvalidToken        = "invalid_token"
	codeUnsupportedProtocol = "unsupported_protocol"
	codeRateLimited         = "rate_limited"
	codePayloadTooLarge     = "payload_too_large"
	codeConflict            = "conflict"
)

// maxMessageLen bounds server-provided messages kept in errors (they end up
// in logs and in the state file).
const maxMessageLen = 300

// APIError is a non-2xx answer from the server.
type APIError struct {
	Method     string
	Path       string
	StatusCode int
	Code       string // error.code from the body, sanitized ("" if absent)
	Message    string // error.message from the body, sanitized
}

// Error renders "POST /api/agent/v1/report: HTTP 401 unauthorized: message".
func (e *APIError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s: HTTP %d", e.Method, e.Path, e.StatusCode)
	if e.Code != "" {
		b.WriteString(" " + e.Code)
	} else if txt := http.StatusText(e.StatusCode); txt != "" {
		b.WriteString(" " + strings.ToLower(txt))
	}
	if e.Message != "" {
		b.WriteString(": " + e.Message)
	}
	return b.String()
}

// Is maps the status code (or the error code) to the sentinel errors.
func (e *APIError) Is(target error) bool {
	switch target {
	case ErrUnauthorized:
		return e.StatusCode == http.StatusUnauthorized || e.Code == codeUnauthorized || e.Code == codeInvalidToken
	case ErrPayloadTooLarge:
		return e.StatusCode == http.StatusRequestEntityTooLarge || e.Code == codePayloadTooLarge
	case ErrUnsupportedProtocol:
		return e.StatusCode == http.StatusUpgradeRequired || e.Code == codeUnsupportedProtocol
	case ErrConflict:
		return e.StatusCode == http.StatusConflict || e.Code == codeConflict
	case ErrRateLimited:
		return e.StatusCode == http.StatusTooManyRequests || e.Code == codeRateLimited
	}
	return false
}

// Retryable reports whether retrying the same request later may succeed
// (server-side failures); client errors other than 429 are not retryable
// without a change on either side.
func (e *APIError) Retryable() bool {
	return e.StatusCode >= 500 || e.StatusCode == http.StatusTooManyRequests || e.StatusCode == http.StatusRequestTimeout
}

// RateLimitedError is returned for HTTP 429. RetryAfter is the delay asked by
// the server (0 when the header was absent or invalid).
type RateLimitedError struct {
	RetryAfter time.Duration
	Err        *APIError
}

// Error implements error.
func (e *RateLimitedError) Error() string {
	msg := "rate limited by the server"
	if e.Err != nil {
		msg = e.Err.Error()
	}
	if e.RetryAfter > 0 {
		msg += fmt.Sprintf(" (retry after %s)", e.RetryAfter)
	}
	return msg
}

// Unwrap exposes the underlying APIError.
func (e *RateLimitedError) Unwrap() error {
	if e.Err == nil {
		return nil
	}
	return e.Err
}

// Is makes errors.Is(err, ErrRateLimited) work.
func (e *RateLimitedError) Is(target error) bool { return target == ErrRateLimited }

// sanitize strips control characters and bounds the length of untrusted
// server text before it reaches a log or a terminal (no escape injection).
func sanitize(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > limit {
		cut := limit
		for cut > 0 && s[cut]&0xC0 == 0x80 {
			cut--
		}
		s = s[:cut] + "…"
	}
	return s
}

// sanitizeCode keeps error codes to a safe identifier alphabet.
func sanitizeCode(s string) string {
	s = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '.' || r == '-' {
			return r
		}
		return -1
	}, strings.ToLower(s))
	if len(s) > 64 {
		s = s[:64]
	}
	return s
}
