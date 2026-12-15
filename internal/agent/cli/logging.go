package cli

import (
	"io"
	"log/slog"
)

// newLogger returns a logfmt logger: readable in journalctl and easy to
// parse. Secrets never reach it (config and clients implement LogValuer /
// String with redaction).
func newLogger(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: level}))
}
