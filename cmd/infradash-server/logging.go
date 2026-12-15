package main

import (
	"io"
	"log/slog"

	"github.com/infradash/infradash/internal/server/config"
	"github.com/infradash/infradash/internal/server/middleware"
)

// newLogger builds the process logger: JSON (production) or text (dev), at
// the configured level, with request IDs added to records logged with a
// request context.
func newLogger(w io.Writer, cfg *config.Config) *slog.Logger {
	opts := &slog.HandlerOptions{Level: cfg.LogLevel}
	var h slog.Handler
	if cfg.LogFormat == "text" {
		h = slog.NewTextHandler(w, opts)
	} else {
		h = slog.NewJSONHandler(w, opts)
	}
	return slog.New(middleware.NewContextLogHandler(h))
}
