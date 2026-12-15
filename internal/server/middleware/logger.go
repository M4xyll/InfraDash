package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/infradash/infradash/internal/server/httpx"
)

// quietPaths are probed every few seconds by orchestrators; logging them would
// drown the access log.
var quietPaths = map[string]bool{"/healthz": true, "/readyz": true}

// Logger writes one structured access-log record per request: method, path
// (never the query string, which may carry tickets or search terms), status,
// bytes, duration_ms, ip and request_id. 5xx responses are logged at WARN,
// everything else at INFO. Health probes are not logged.
//
// When the handler panics, the record is written with status 500 and the panic
// is re-raised for Recoverer, which must therefore sit before Logger.
func Logger(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if quietPaths[r.URL.Path] {
				next.ServeHTTP(w, r)
				return
			}
			start := time.Now()
			rw := wrapResponseWriter(w)
			defer func() {
				rec := recover()
				status := rw.Status()
				if rec != nil && !rw.wroteHeader {
					status = http.StatusInternalServerError
				}
				level := slog.LevelInfo
				if status >= 500 {
					level = slog.LevelWarn
				}
				// context.Background: the attributes below already carry the
				// request ID; the request context would make the context log
				// handler add it a second time.
				log.LogAttrs(context.Background(), level, "http request",
					slog.String("method", r.Method),
					slog.String("path", r.URL.Path),
					slog.Int("status", status),
					slog.Int64("bytes", rw.bytes),
					slog.Float64("duration_ms", durationMS(time.Since(start))),
					slog.String("ip", httpx.ClientIPString(r.Context())),
					slog.String("request_id", RequestIDFromContext(r.Context())),
				)
				if rec != nil {
					panic(rec)
				}
			}()
			next.ServeHTTP(rw, r)
		})
	}
}

// durationMS returns d in milliseconds with microsecond precision.
func durationMS(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000
}
