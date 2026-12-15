package authtest

import (
	"context"
	"crypto/rand"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/M4xyll/InfraDash/internal/server/audit"
	"github.com/M4xyll/InfraDash/internal/server/config"
	"github.com/M4xyll/InfraDash/internal/server/core"
	"github.com/M4xyll/InfraDash/internal/server/events"
	"github.com/M4xyll/InfraDash/internal/server/livecache"
	"github.com/M4xyll/InfraDash/internal/server/secrets"
	"github.com/M4xyll/InfraDash/internal/server/settings"
)

// NewDeps builds the shared dependencies over pool with a random secret key
// and insecure cookies (httptest has no TLS).
func NewDeps(t testing.TB, pool *pgxpool.Pool) *core.Deps {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("random key: %v", err)
	}
	box, err := secrets.NewBox(key)
	if err != nil {
		t.Fatalf("secrets box: %v", err)
	}
	store, err := settings.NewStore(context.Background(), pool)
	if err != nil {
		t.Fatalf("settings store: %v", err)
	}
	log := DiscardLogger()
	return &core.Deps{
		Config:   &config.Config{InsecureCookies: true, Version: "test", SecretKey: key},
		DB:       pool,
		Log:      log,
		Bus:      events.NewBus(log),
		Audit:    audit.NewLogger(pool, log),
		Secrets:  box,
		Settings: store,
		Live:     livecache.New(),
	}
}
