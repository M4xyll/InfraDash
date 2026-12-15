package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	readHeaderTimeout = 10 * time.Second
	// readTimeout covers headers + body; hijacked WebSockets are unaffected
	// (net/http clears deadlines on hijack).
	readTimeout    = 60 * time.Second
	idleTimeout    = 120 * time.Second
	maxHeaderBytes = 1 << 20
	// shutdownTimeout is the graceful shutdown budget (in-flight requests and
	// WebSocket close handshakes).
	shutdownTimeout = 20 * time.Second
)

// newHTTPServer configures the server. There is deliberately no WriteTimeout:
// it would kill long-lived WebSockets; API requests are bounded by the
// APITimeout middleware instead.
func (a *App) newHTTPServer() (*http.Server, error) {
	srv := &http.Server{
		Addr:              a.cfg.Listen,
		Handler:           a.handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		ErrorLog:          newServerErrorLog(a.log.With("component", "http")),
	}
	if a.cfg.TLSEnabled() {
		tlsCfg, err := newTLSConfig(a.cfg.TLSCert, a.cfg.TLSKey, a.log.With("component", "tls"))
		if err != nil {
			return nil, err
		}
		srv.TLSConfig = tlsCfg
	}
	return srv, nil
}

// Serve runs the server until ctx is cancelled (or the listener fails), then
// shuts down gracefully within shutdownTimeout.
func (a *App) Serve(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel() // stops module workers whatever the exit path

	if err := a.announceSetup(ctx); err != nil {
		return err
	}
	srv, err := a.newHTTPServer()
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", a.cfg.Listen)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", a.cfg.Listen, err)
	}
	// Workers start only once the port is ours: an instance that cannot bind
	// must not run background jobs against the shared database.
	if err := a.startModules(ctx); err != nil {
		_ = ln.Close()
		return err
	}

	serveErr := make(chan error, 1)
	go func() {
		if a.cfg.TLSEnabled() {
			serveErr <- srv.ServeTLS(ln, "", "") // certificate from TLSConfig.GetCertificate
		} else {
			serveErr <- srv.Serve(ln)
		}
	}()
	a.log.Info("InfraDash server started",
		"version", a.cfg.Version,
		"addr", ln.Addr().String(),
		"tls", a.cfg.TLSEnabled(),
		"public_url", a.cfg.PublicURL,
		"dev", a.cfg.Dev,
	)

	select {
	case err := <-serveErr:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
	}
	return a.shutdown(srv)
}

// shutdown stops accepting connections, waits for in-flight requests and
// closes WebSockets (in parallel), forcing the remaining connections closed
// when the budget is exhausted.
func (a *App) shutdown(srv *http.Server) error {
	a.log.Info("shutting down", "timeout", shutdownTimeout.String())
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	var wg sync.WaitGroup
	for _, d := range a.drainers() {
		wg.Go(func() {
			if err := d.Drain(ctx); err != nil {
				a.log.Warn("connections not drained in time", "err", err)
			}
		})
	}
	err := srv.Shutdown(ctx)
	if err != nil {
		a.log.Warn("graceful shutdown incomplete, closing remaining connections", "err", err)
		_ = srv.Close()
	}
	wg.Wait()
	if err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("shutdown: %w", err)
	}
	a.log.Info("server stopped")
	return nil
}
