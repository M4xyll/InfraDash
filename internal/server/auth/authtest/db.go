// Package authtest provides helpers for database integration tests of the
// auth, users and auditlog packages: an isolated migrated database, the
// shared dependencies, an HTTP router wired like the application and a small
// cookie/CSRF-aware client. It is only imported by tests.
package authtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/db"
)

// EnvDatabaseURL names the variable holding the test PostgreSQL DSN.
const EnvDatabaseURL = "INFRADASH_TEST_DATABASE_URL"

// EnvTestLog enables server logs on stderr during tests when set to "1".
const EnvTestLog = "INFRADASH_TEST_LOG"

// DiscardLogger returns a logger that drops everything, unless
// INFRADASH_TEST_LOG=1 in which case it writes debug logs to stderr.
func DiscardLogger() *slog.Logger {
	if os.Getenv(EnvTestLog) == "1" {
		return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
	}
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// NewDB returns a pool on a freshly created and migrated database, dropped
// when the test ends. Each call gets its own database so test packages can
// run in parallel against the same server. The test is skipped when
// INFRADASH_TEST_DATABASE_URL is not set.
func NewDB(t testing.TB) *pgxpool.Pool {
	t.Helper()
	base := os.Getenv(EnvDatabaseURL)
	if base == "" {
		t.Skipf("%s not set: skipping database integration test", EnvDatabaseURL)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	cfg, err := pgxpool.ParseConfig(base)
	if err != nil {
		t.Fatalf("parse %s: %v", EnvDatabaseURL, err)
	}
	name := "infradash_test_" + randomHex(t, 8)
	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatalf("connect test database: %v", err)
	}
	// name is generated above (hex only), never user input.
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		_ = admin.Close(ctx)
		t.Fatalf("create test database: %v", err)
	}
	_ = admin.Close(ctx)

	cfg.ConnConfig.Database = name
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		cctx, ccancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer ccancel()
		conn, err := pgx.Connect(cctx, base)
		if err != nil {
			t.Logf("drop test database %s: %v", name, err)
			return
		}
		defer conn.Close(cctx)
		if _, err := conn.Exec(cctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Logf("drop test database %s: %v", name, err)
		}
	})
	if err := db.Migrate(ctx, pool, DiscardLogger()); err != nil {
		t.Fatalf("migrate test database: %v", err)
	}
	return pool
}

func randomHex(t testing.TB, n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("random: %v", err)
	}
	return hex.EncodeToString(b)
}
