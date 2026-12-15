package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/config"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/webui"
)

// App is a fully wired server, ready to Serve.
type App struct {
	cfg     *config.Config
	log     *slog.Logger
	shared  *shared
	auth    *auth.Service
	modules []core.Module
	handler http.Handler
}

// Run builds the application and serves until SIGINT/SIGTERM, then shuts
// down gracefully. A second signal during shutdown terminates immediately.
func Run(cfg *config.Config, log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		stop() // restore default signal handling: a second ^C kills the process
	}()

	a, err := New(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer a.Close()
	return a.Serve(ctx)
}

// New connects to the database, applies migrations and builds every module
// and the HTTP handler. ctx bounds the initialisation only.
func New(ctx context.Context, cfg *config.Config, log *slog.Logger) (*App, error) {
	sh, err := buildShared(ctx, cfg, log)
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			sh.close()
		}
	}()

	authSvc, err := auth.New(sh.depsFor("auth"))
	if err != nil {
		return nil, fmt.Errorf("auth: %w", err)
	}
	mods, err := buildModules(sh, &kernel{auth: authSvc})
	if err != nil {
		return nil, err
	}
	spa, err := webui.New()
	if err != nil {
		return nil, err
	}

	ok = true
	return &App{
		cfg:     cfg,
		log:     log,
		shared:  sh,
		auth:    authSvc,
		modules: mods,
		handler: newRouter(cfg, log, authSvc, mods, spa),
	}, nil
}

// Handler returns the root HTTP handler (useful for in-process tests).
func (a *App) Handler() http.Handler { return a.handler }

// Close releases the resources held by the application. Call it after Serve
// returned.
func (a *App) Close() {
	a.shared.close()
}

// startModules starts the background work of every core.Starter with ctx.
func (a *App) startModules(ctx context.Context) error {
	for _, m := range a.modules {
		if s, ok := m.(core.Starter); ok {
			if err := s.Start(ctx); err != nil {
				return fmt.Errorf("start module %s: %w", m.Name(), err)
			}
		}
	}
	return nil
}

// drainer is implemented by modules holding connections that
// http.Server.Shutdown cannot see (hijacked WebSockets): Drain closes them and
// waits until they are gone or ctx is done.
type drainer interface {
	Drain(ctx context.Context) error
}

func (a *App) drainers() []drainer {
	var out []drainer
	for _, m := range a.modules {
		if d, ok := m.(drainer); ok {
			out = append(out, d)
		}
	}
	return out
}
