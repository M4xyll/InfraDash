package middleware

import (
	"context"
	"log/slog"
)

// NewContextLogHandler wraps h so that records logged with a request context
// (slog.InfoContext, Logger.ErrorContext...) automatically carry the
// request_id attribute, which lets operators correlate module logs with the
// access log line of the request.
func NewContextLogHandler(h slog.Handler) slog.Handler {
	return contextLogHandler{h}
}

type contextLogHandler struct {
	slog.Handler
}

func (h contextLogHandler) Handle(ctx context.Context, rec slog.Record) error {
	if id := RequestIDFromContext(ctx); id != "" {
		// Clone: the record may share its attribute array with the caller.
		rec = rec.Clone()
		rec.AddAttrs(slog.String("request_id", id))
	}
	return h.Handler.Handle(ctx, rec)
}

func (h contextLogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return contextLogHandler{h.Handler.WithAttrs(attrs)}
}

func (h contextLogHandler) WithGroup(name string) slog.Handler {
	return contextLogHandler{h.Handler.WithGroup(name)}
}
