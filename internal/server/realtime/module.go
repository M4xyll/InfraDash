package realtime

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"

	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
	"github.com/infradash/infradash/internal/server/middleware"
	"github.com/infradash/infradash/internal/server/ratelimit"
)

const (
	// wsRoute is the WebSocket route relative to /api/v1.
	wsRoute = "/realtime/ws"
	// WSPath is the absolute WebSocket path (exempted from the API timeout).
	WSPath = "/api/v1" + wsRoute
	// ticketsPerMinute limits ticket issuance per user (reconnect storms of a
	// misbehaving client must not exhaust the pending-ticket capacity).
	ticketsPerMinute = 30
)

// Module is the realtime module (core.Module, core.PublicAPIRoutes,
// core.Starter).
type Module struct {
	log           *slog.Logger
	bus           *events.Bus
	hub           *hub
	tickets       *ticketStore
	issueLimiter  *ratelimit.Limiter
	origins       *middleware.OriginPolicy
	acceptOptions *websocket.AcceptOptions
}

var (
	_ core.Module          = (*Module)(nil)
	_ core.PublicAPIRoutes = (*Module)(nil)
	_ core.Starter         = (*Module)(nil)
)

// New creates the module.
func New(d *core.Deps) (*Module, error) {
	if d.Bus == nil || d.Config == nil || d.Log == nil {
		return nil, errors.New("realtime: bus, config and logger are required")
	}
	origins := middleware.NewOriginPolicy(d.Config)
	return &Module{
		log:          d.Log,
		bus:          d.Bus,
		hub:          newHub(d.Log, maxConnections, maxConnectionsPerUser),
		tickets:      newTicketStore(ticketTTL, maxPendingTickets, time.Now),
		issueLimiter: ratelimit.PerMinute(ticketsPerMinute),
		origins:      origins,
		// Origin is validated by OriginPolicy first (scheme-aware); the
		// library re-checks it against the same trusted origins. Never
		// InsecureSkipVerify. Compression off: tiny messages, and it avoids
		// compression side channels.
		acceptOptions: &websocket.AcceptOptions{
			OriginPatterns:  originPatterns(origins.TrustedOrigins()),
			CompressionMode: websocket.CompressionDisabled,
		},
	}, nil
}

// Name implements core.Module.
func (m *Module) Name() string { return "realtime" }

// RegisterRoutes implements core.Module.
func (m *Module) RegisterRoutes(r chi.Router) {
	r.Post("/realtime/ticket", httpx.H(m.handleTicket))
}

// RegisterPublicAPIRoutes implements core.PublicAPIRoutes: the WebSocket
// route authenticates with its ticket.
func (m *Module) RegisterPublicAPIRoutes(r chi.Router) {
	r.Get(wsRoute, m.handleWS)
}

// Start implements core.Starter: event fan-out and housekeeping. Cancelling
// ctx closes every WebSocket with 1001 (going away).
func (m *Module) Start(ctx context.Context) error {
	sub := m.bus.Subscribe("realtime", busBuffer)
	go m.hub.run(ctx, sub)
	go m.tickets.run(ctx, ticketJanitorInterval)
	go m.issueLimiter.Run(ctx, 10*time.Minute)
	return nil
}

// Drain closes every WebSocket and waits until all sessions ended or ctx is
// done. Hijacked connections are invisible to http.Server.Shutdown, so the
// application calls this during graceful shutdown.
func (m *Module) Drain(ctx context.Context) error {
	m.hub.shutdown()
	return m.hub.wait(ctx)
}

// IssueTicket returns a single-use ticket valid for 30 s that authenticates
// one WebSocket connection with a snapshot of p.
func (m *Module) IssueTicket(p *identity.Principal) (ticket string, expiresAt time.Time, err error) {
	return m.tickets.issue(p)
}
