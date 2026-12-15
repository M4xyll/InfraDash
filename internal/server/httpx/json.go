package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/infradash/infradash/internal/server/db"
)

// MaxBodyBytes is the default request body limit.
const MaxBodyBytes = 1 << 20

type errorBody struct {
	Error errorPayload `json:"error"`
}

type errorPayload struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Details map[string]string `json:"details,omitempty"`
}

// WriteJSON writes v as JSON with the given status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(true)
	if err := enc.Encode(v); err != nil {
		slog.Error("httpx: encode response", "err", err)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, `{"error":{"code":"internal","message":"Internal server error"}}`+"\n")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

// OK writes a 200 JSON response.
func OK(w http.ResponseWriter, v any) { WriteJSON(w, http.StatusOK, v) }

// Created writes a 201 JSON response.
func Created(w http.ResponseWriter, v any) { WriteJSON(w, http.StatusCreated, v) }

// NoContent writes a 204 response.
func NoContent(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }

// WriteError maps err to the API error format. Unknown errors become 500 and are
// logged with the request context; their message is never sent to the client.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	if err == nil {
		return
	}
	apiErr, ok := AsError(err)
	if !ok {
		switch {
		case db.IsNoRows(err):
			apiErr = NotFound("")
		case db.IsUniqueViolation(err):
			apiErr = Conflict("A resource with the same unique value already exists")
		case db.IsForeignKeyViolation(err):
			apiErr = NewError(http.StatusUnprocessableEntity, CodeValidation, "A referenced resource does not exist or is still in use")
		case db.IsCheckViolation(err):
			apiErr = NewError(http.StatusUnprocessableEntity, CodeValidation, "A value is out of the allowed range")
		case errors.Is(err, context.Canceled):
			// Client went away; nothing useful to write.
			return
		case errors.Is(err, context.DeadlineExceeded):
			apiErr = NewError(http.StatusServiceUnavailable, CodeInternal, "The operation timed out")
		default:
			apiErr = Internal(err)
		}
		if apiErr.Err == nil {
			apiErr = apiErr.WithCause(err)
		}
	}
	if apiErr.Status >= 500 {
		slog.ErrorContext(r.Context(), "request failed",
			"method", r.Method, "path", r.URL.Path, "status", apiErr.Status, "err", apiErr.Error())
	}
	if apiErr.Status == http.StatusTooManyRequests && w.Header().Get("Retry-After") == "" {
		w.Header().Set("Retry-After", "60")
	}
	WriteJSON(w, apiErr.Status, errorBody{Error: errorPayload{
		Code:    apiErr.Code,
		Message: apiErr.Message,
		Details: apiErr.Details,
	}})
}

// HandlerFunc is an http handler that returns an error.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

// H adapts an error-returning handler to http.HandlerFunc.
func H(fn HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := fn(w, r); err != nil {
			WriteError(w, r, err)
		}
	}
}

// DecodeJSON decodes a single JSON object from the request body into dst.
// Unknown fields are rejected and the body is limited to MaxBodyBytes.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	return DecodeJSONLimit(w, r, dst, MaxBodyBytes)
}

// DecodeJSONLimit is DecodeJSON with a custom size limit.
func DecodeJSONLimit(w http.ResponseWriter, r *http.Request, dst any, limit int64) error {
	ct := r.Header.Get("Content-Type")
	if ct != "" && !strings.HasPrefix(strings.ToLower(ct), "application/json") {
		return NewError(http.StatusUnsupportedMediaType, CodeBadRequest, "Content-Type must be application/json")
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return decodeError(err)
	}
	if dec.More() {
		return BadRequest("Request body must contain a single JSON object")
	}
	if _, err := dec.Token(); err != io.EOF {
		return BadRequest("Request body must contain a single JSON object")
	}
	return nil
}

func decodeError(err error) error {
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	var maxErr *http.MaxBytesError
	switch {
	case errors.As(err, &maxErr):
		return NewError(http.StatusRequestEntityTooLarge, CodePayloadTooLarge, "Request body is too large")
	case errors.As(err, &syntaxErr):
		return BadRequest(fmt.Sprintf("Malformed JSON at position %d", syntaxErr.Offset))
	case errors.Is(err, io.ErrUnexpectedEOF):
		return BadRequest("Malformed JSON")
	case errors.As(err, &typeErr):
		if typeErr.Field != "" {
			return FieldError(typeErr.Field, "has an invalid type")
		}
		return BadRequest("Invalid value type in JSON body")
	case errors.Is(err, io.EOF):
		return BadRequest("Request body must not be empty")
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		field := strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`)
		return FieldError(field, "is not a known field")
	default:
		return BadRequest("Invalid JSON body")
	}
}
