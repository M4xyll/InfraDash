package realtime

import (
	"errors"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

type ticketResponse struct {
	Ticket    string    `json:"ticket"`
	ExpiresAt time.Time `json:"expires_at"`
}

// handleTicket issues a WebSocket ticket to the authenticated caller.
func (m *Module) handleTicket(w http.ResponseWriter, r *http.Request) error {
	p := identity.FromContext(r.Context())
	if p == nil {
		return httpx.Unauthorized("")
	}
	if !m.issueLimiter.Allow(p.UserID) {
		return httpx.RateLimited()
	}
	ticket, expiresAt, err := m.IssueTicket(p)
	if err != nil {
		if errors.Is(err, errTooManyTickets) {
			return httpx.RateLimited()
		}
		return err
	}
	httpx.OK(w, ticketResponse{Ticket: ticket, ExpiresAt: expiresAt.UTC()})
	return nil
}

// handleWS upgrades the connection after validating Origin, the ticket and
// the connection limits (in that order, all before the upgrade so failures
// are plain JSON HTTP errors).
func (m *Module) handleWS(w http.ResponseWriter, r *http.Request) {
	if !m.origins.Allowed(r) {
		httpx.WriteError(w, r, httpx.Forbidden("Cross-origin WebSocket connections are not allowed"))
		return
	}
	p, ok := m.tickets.redeem(r.URL.Query().Get("ticket"))
	if !ok {
		httpx.WriteError(w, r, httpx.NewError(http.StatusUnauthorized, httpx.CodeInvalidToken, "Invalid or expired realtime ticket"))
		return
	}
	c := newClient(p, sendQueueSize)
	if err := m.hub.register(c); err != nil {
		httpx.WriteError(w, r, registerError(err))
		return
	}
	defer m.hub.unregister(c)

	conn, err := websocket.Accept(w, r, m.acceptOptions)
	if err != nil {
		// Accept already wrote the HTTP error response.
		m.log.Debug("realtime: upgrade failed", "err", err)
		return
	}
	conn.SetReadLimit(readLimit)
	m.log.Debug("realtime: connection opened", "user_id", p.UserID)
	s := &session{conn: conn, client: c, log: m.log, maxAge: connectionMaxAge()}
	s.run()
}

func registerError(err error) *httpx.Error {
	switch {
	case errors.Is(err, errTooManyForUser):
		return httpx.NewError(http.StatusTooManyRequests, httpx.CodeRateLimited, "Too many realtime connections for this user")
	case errors.Is(err, errTooManyConnections):
		return httpx.NewError(http.StatusServiceUnavailable, httpx.CodeRateLimited, "Realtime connection capacity reached, retry later")
	default:
		return httpx.NewError(http.StatusServiceUnavailable, httpx.CodeInternal, "Server is shutting down")
	}
}
