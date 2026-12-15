package middleware

import (
	"context"
	"net/http"
	"slices"
	"time"
)

// APIRequestTimeout bounds the context of every /api/v1 request so that slow
// queries are cancelled. The HTTP server has no global WriteTimeout (it would
// kill WebSockets), this is the replacement for API calls.
const APIRequestTimeout = 30 * time.Second

// APITimeout applies APIRequestTimeout to every request except the exact
// paths listed in exempt (the WebSocket endpoint).
func APITimeout(exempt ...string) func(http.Handler) http.Handler {
	return Timeout(APIRequestTimeout, exempt...)
}

// Timeout cancels the request context after d, except for the exact paths in
// exempt. Handlers observe the deadline through their context (database
// calls, outbound requests) and httpx.WriteError maps DeadlineExceeded to 503.
func Timeout(d time.Duration, exempt ...string) func(http.Handler) http.Handler {
	exempt = slices.Clone(exempt)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if slices.Contains(exempt, r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
