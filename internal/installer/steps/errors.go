package steps

import (
	"context"
	"errors"
	"fmt"
)

// HintError attaches a remediation hint to an error. UIs show the hint
// under the error message.
type HintError struct {
	Err  error
	Hint string
}

// Error implements error.
func (e *HintError) Error() string { return e.Err.Error() }

// Unwrap returns the wrapped error.
func (e *HintError) Unwrap() error { return e.Err }

// WithHint wraps err with a remediation hint (nil stays nil).
func WithHint(err error, hint string) error {
	if err == nil {
		return nil
	}
	return &HintError{Err: err, Hint: hint}
}

// Hintf builds a new error with a hint.
func Hintf(hint, format string, args ...any) error {
	return &HintError{Err: fmt.Errorf(format, args...), Hint: hint}
}

// HintOf returns the innermost hint attached to err, if any.
func HintOf(err error) string {
	var h *HintError
	if errors.As(err, &h) {
		return h.Hint
	}
	return ""
}

// ErrCancelled is returned when the run is interrupted by the user.
var ErrCancelled = errors.New("installation cancelled")

const rerunHint = "Nothing is left half-configured: re-run the installer, it is safe to run again."

// classify turns context errors into a user-facing cancellation error.
func classify(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if ctx.Err() != nil && (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.Canceled)) {
		return WithHint(ErrCancelled, rerunHint)
	}
	return err
}

// redactedError carries an already-redacted message while keeping the
// original chain for errors.Is/As (hints, sentinel errors).
type redactedError struct {
	msg string
	err error
}

func (e *redactedError) Error() string { return e.msg }
func (e *redactedError) Unwrap() error { return e.err }
