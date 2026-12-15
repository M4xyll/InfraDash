package middleware

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/infradash/infradash/internal/server/httpx"
)

// internalErrorBody mirrors the API error envelope (docs/api.md).
type internalErrorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// Recoverer turns handler panics into a JSON 500 response and logs the panic
// value with its stack trace. Nothing about the panic is sent to the client.
// http.ErrAbortHandler is re-raised so net/http can abort the response as
// intended (and without logging a stack trace).
func Recoverer(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rw := wrapResponseWriter(w)
			defer func() {
				rec := recover()
				if rec == nil {
					return
				}
				if err, ok := rec.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(rec)
				}
				// Background context: request_id is already an explicit attribute.
				log.LogAttrs(context.Background(), slog.LevelError, "panic recovered",
					slog.Any("panic", rec),
					slog.String("method", r.Method),
					slog.String("path", r.URL.Path),
					slog.String("request_id", RequestIDFromContext(r.Context())),
					slog.String("stack", string(debug.Stack())),
				)
				if rw.wroteHeader {
					// Headers (and maybe part of the body) are gone; the
					// truncated response is the best we can do.
					return
				}
				var body internalErrorBody
				body.Error.Code = httpx.CodeInternal
				body.Error.Message = "Internal server error"
				httpx.WriteJSON(rw, http.StatusInternalServerError, body)
			}()
			next.ServeHTTP(rw, r)
		})
	}
}
