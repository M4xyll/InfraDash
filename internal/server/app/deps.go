package app

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/config"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/internal/server/livecache"
	"github.com/infradash/infradash/internal/server/secrets"
	"github.com/infradash/infradash/internal/server/settings"
)

// shared holds the process-wide services, built once at startup. They are the
// only "global" state of the server and are handed to modules via core.Deps.
type shared struct {
	cfg      *config.Config
	log      *slog.Logger
	pool     *pgxpool.Pool
	settings *settings.Store
	secrets  *secrets.Box
	bus      *events.Bus
	audit    *audit.Logger
	live     *livecache.Cache
}

// buildShared connects to the database (waiting for it if needed), applies
// pending migrations and builds the shared services.
func buildShared(ctx context.Context, cfg *config.Config, log *slog.Logger) (*shared, error) {
	// Validate the key before touching the database: a bad key is a
	// configuration error and must fail fast.
	box, err := secrets.NewBox(cfg.SecretKey)
	if err != nil {
		return nil, fmt.Errorf("secret key: %w", err)
	}

	dbLog := log.With("component", "db")
	pool, err := db.Connect(ctx, cfg.DatabaseURL, dbLog)
	if err != nil {
		return nil, err
	}
	if err := db.Migrate(ctx, pool, dbLog); err != nil {
		pool.Close()
		return nil, err
	}
	store, err := settings.NewStore(ctx, pool)
	if err != nil {
		pool.Close()
		return nil, err
	}

	return &shared{
		cfg:      cfg,
		log:      log,
		pool:     pool,
		settings: store,
		secrets:  box,
		bus:      events.NewBus(log.With("component", "events")),
		audit:    audit.NewLogger(pool, log.With("component", "audit")),
		live:     livecache.New(),
	}, nil
}

// depsFor returns the dependencies of one module: a fresh copy (a module
// cannot alter what others receive) whose logger is tagged with the module
// name.
func (s *shared) depsFor(module string) *core.Deps {
	return &core.Deps{
		Config:   s.cfg,
		DB:       s.pool,
		Log:      s.log.With("module", module),
		Bus:      s.bus,
		Audit:    s.audit,
		Secrets:  s.secrets,
		Settings: s.settings,
		Live:     s.live,
	}
}

// close releases the database pool (blocks until connections are returned).
func (s *shared) close() {
	s.pool.Close()
}
