// Package httpx contains the HTTP helpers shared by every server module:
// error model, JSON encoding/decoding, pagination, path parameters and
// validation. Handlers return errors; WriteError maps them to the API error
// format without ever leaking internal details.
package httpx

import (
	"errors"
	"fmt"
	"net/http"
)

// Error codes (docs/api.md).
const (
	CodeBadRequest          = "bad_request"
	CodeValidation          = "validation_failed"
	CodeUnauthorized        = "unauthorized"
	CodeMFARequired         = "mfa_required"
	CodeForbidden           = "forbidden"
	CodeNotFound            = "not_found"
	CodeConflict            = "conflict"
	CodeRateLimited         = "rate_limited"
	CodePayloadTooLarge     = "payload_too_large"
	CodeSetupRequired       = "setup_required"
	CodeSetupCompleted      = "setup_completed"
	CodeInvalidToken        = "invalid_token"
	CodeUnsupportedProtocol = "unsupported_protocol"
	CodeModuleDisabled      = "module_disabled"
	CodeInternal            = "internal"
)

// Error is a client-facing API error. Message and Details are sent to the
// client; Err (the cause) is only logged.
type Error struct {
	Status  int
	Code    string
	Message string
	Details map[string]string
	Err     error
}

func (e *Error) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Err)
	}
	return e.Code + ": " + e.Message
}

func (e *Error) Unwrap() error { return e.Err }

// WithCause attaches an internal cause (logged, never sent).
func (e *Error) WithCause(err error) *Error {
	c := *e
	c.Err = err
	return &c
}

// NewError builds an API error.
func NewError(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

func BadRequest(msg string) *Error { return NewError(http.StatusBadRequest, CodeBadRequest, msg) }

func Unauthorized(msg string) *Error {
	if msg == "" {
		msg = "Authentication required"
	}
	return NewError(http.StatusUnauthorized, CodeUnauthorized, msg)
}

func Forbidden(msg string) *Error {
	if msg == "" {
		msg = "You do not have permission to perform this action"
	}
	return NewError(http.StatusForbidden, CodeForbidden, msg)
}

func NotFound(what string) *Error {
	if what == "" {
		what = "Resource"
	}
	return NewError(http.StatusNotFound, CodeNotFound, what+" not found")
}

func Conflict(msg string) *Error { return NewError(http.StatusConflict, CodeConflict, msg) }

func RateLimited() *Error {
	return NewError(http.StatusTooManyRequests, CodeRateLimited, "Too many requests, slow down")
}

func Internal(err error) *Error {
	return &Error{Status: http.StatusInternalServerError, Code: CodeInternal, Message: "Internal server error", Err: err}
}

// Validation builds a 422 error with per-field messages.
func Validation(details map[string]string) *Error {
	return &Error{
		Status:  http.StatusUnprocessableEntity,
		Code:    CodeValidation,
		Message: "Validation failed",
		Details: details,
	}
}

// FieldError is a shortcut for a single-field validation error.
func FieldError(field, msg string) *Error { return Validation(map[string]string{field: msg}) }

// AsError extracts an *Error from err.
func AsError(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}
