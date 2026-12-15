package app

import (
	"context"
	"log"
	"log/slog"
	"strings"
)

// newServerErrorLog routes net/http's internal error log to slog. TLS
// handshake failures (scanners, clients with outdated stacks) are demoted to
// DEBUG so they do not flood the logs of internet-facing instances.
func newServerErrorLog(l *slog.Logger) *log.Logger {
	return log.New(serverLogWriter{log: l}, "", 0)
}

type serverLogWriter struct {
	log *slog.Logger
}

func (w serverLogWriter) Write(p []byte) (int, error) {
	msg := strings.TrimSpace(string(p))
	level := slog.LevelWarn
	if strings.Contains(msg, "TLS handshake error") {
		level = slog.LevelDebug
	}
	w.log.Log(context.Background(), level, msg)
	return len(p), nil
}
