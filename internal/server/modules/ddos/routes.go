package ddos

import (
	"github.com/go-chi/chi/v5"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

// WebhookPathPrefix is the public path of inbound webhooks; the full URL of an
// integration is <public url> + WebhookPathPrefix + <integration id>.
const WebhookPathPrefix = "/api/hooks/ddos/"

// RegisterRoutes implements core.Module.
//
//	GET /ddos/summary        ddos:read
//	GET /ddos/events         ddos:read
//	GET /ddos/events/{id}    ddos:read
//	GET /ddos/ips            ddos:read
func (m *Module) RegisterRoutes(r chi.Router) {
	read := identity.Require(identity.PermDDoSRead)
	r.With(read).Get("/ddos/summary", httpx.H(m.handleSummary))
	r.With(read).Get("/ddos/events", httpx.H(m.handleListEvents))
	r.With(read).Get("/ddos/events/{id}", httpx.H(m.handleGetEvent))
	r.With(read).Get("/ddos/ips", httpx.H(m.handleListIPs))
}

// RegisterRootRoutes implements core.RootRoutes.
//
//	POST /api/hooks/ddos/{integration_id}   public, HMAC-signed (see webhook.go)
func (m *Module) RegisterRootRoutes(r chi.Router) {
	r.Post(WebhookPathPrefix+"{integration_id}", httpx.H(m.handleWebhook))
}
