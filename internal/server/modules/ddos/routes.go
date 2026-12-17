package ddos

import (
	"github.com/go-chi/chi/v5"

	"github.com/M4xyll/InfraDash/internal/server/features"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
	"github.com/M4xyll/InfraDash/internal/server/identity"
)

// WebhookPathPrefix is the public path of inbound webhooks; the full URL of an
// integration is <public url> + WebhookPathPrefix + <integration id>.
const WebhookPathPrefix = "/api/hooks/ddos/"

// RegisterRoutes implements core.Module. Every route answers 404
// module_disabled while the anti-DDoS module is switched off.
//
//	GET /ddos/summary        ddos:read
//	GET /ddos/events         ddos:read
//	GET /ddos/events/{id}    ddos:read
//	GET /ddos/ips            ddos:read
func (m *Module) RegisterRoutes(r chi.Router) {
	read := identity.Require(identity.PermDDoSRead)
	r.Group(func(r chi.Router) {
		r.Use(features.Gate(m.settings, features.DDoS))
		r.With(read).Get("/ddos/summary", httpx.H(m.handleSummary))
		r.With(read).Get("/ddos/events", httpx.H(m.handleListEvents))
		r.With(read).Get("/ddos/events/{id}", httpx.H(m.handleGetEvent))
		r.With(read).Get("/ddos/ips", httpx.H(m.handleListIPs))
	})
}

// RegisterRootRoutes implements core.RootRoutes.
//
//	POST /api/hooks/ddos/{integration_id}   public, HMAC-signed (see webhook.go)
//
// A disabled module refuses deliveries (404) before any signature work.
func (m *Module) RegisterRootRoutes(r chi.Router) {
	r.With(features.Gate(m.settings, features.DDoS)).
		Post(WebhookPathPrefix+"{integration_id}", httpx.H(m.handleWebhook))
}
