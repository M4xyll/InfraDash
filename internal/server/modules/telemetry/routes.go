package telemetry

import (
	"github.com/go-chi/chi/v5"

	"github.com/M4xyll/InfraDash/internal/server/httpx"
	"github.com/M4xyll/InfraDash/internal/server/identity"
	"github.com/M4xyll/InfraDash/internal/server/ratelimit"
	"github.com/M4xyll/InfraDash/pkg/protocol"
)

// RegisterRoutes implements core.Module (router rooted at /api/v1).
//
//	GET    /agents                              agents:read
//	GET    /agents/install-info                 agents:read
//	GET    /agents/enrollment-tokens            agents:read
//	POST   /agents/enrollment-tokens            agents:write
//	DELETE /agents/enrollment-tokens/{id}       agents:write
//	GET    /agents/{id}                         agents:read
//	PATCH  /agents/{id}                         agents:write
//	POST   /agents/{id}/revoke                  agents:write
//	DELETE /agents/{id}                         agents:write
//	GET    /metrics/assets/{id}                 metrics:read
//	GET    /metrics/live                        metrics:read
//	GET    /bandwidth/summary                   metrics:read
//	GET    /bandwidth/history                   metrics:read
//	GET    /assets/{id}/smart                   assets:read
//	POST   /assets/{id}/smart-tests             assets:write
func (m *Module) RegisterRoutes(r chi.Router) {
	read := identity.Require(identity.PermAgentsRead)
	write := identity.Require(identity.PermAgentsWrite)
	metrics := identity.Require(identity.PermMetricsRead)
	assetRead := identity.Require(identity.PermAssetsRead)
	assetWrite := identity.Require(identity.PermAssetsWrite)

	r.Group(func(r chi.Router) {
		r.Use(identity.RequireAuth)

		r.With(read).Get("/agents", httpx.H(m.handleListAgents))
		r.With(read).Get("/agents/install-info", httpx.H(m.handleInstallInfo))
		r.With(read).Get("/agents/enrollment-tokens", httpx.H(m.handleListEnrollmentTokens))
		r.With(write).Post("/agents/enrollment-tokens", httpx.H(m.handleCreateEnrollmentToken))
		r.With(write).Delete("/agents/enrollment-tokens/{id}", httpx.H(m.handleRevokeEnrollmentToken))
		r.With(read).Get("/agents/{id}", httpx.H(m.handleGetAgent))
		r.With(write).Patch("/agents/{id}", httpx.H(m.handleUpdateAgent))
		r.With(write).Post("/agents/{id}/revoke", httpx.H(m.handleRevokeAgent))
		r.With(write).Delete("/agents/{id}", httpx.H(m.handleDeleteAgent))

		r.With(metrics).Get("/metrics/assets/{id}", httpx.H(m.handleAssetSeries))
		r.With(metrics).Get("/metrics/live", httpx.H(m.handleLive))
		r.With(metrics).Get("/bandwidth/summary", httpx.H(m.handleBandwidthSummary))
		r.With(metrics).Get("/bandwidth/history", httpx.H(m.handleBandwidthHistory))

		r.With(assetRead).Get("/assets/{id}/smart", httpx.H(m.handleAssetSmart))
		r.With(assetWrite).Post("/assets/{id}/smart-tests", httpx.H(m.handleRequestSmartTest))
	})
}

// RegisterRootRoutes implements core.RootRoutes: the public agent API, the
// binary downloads and the install script. No auth middleware runs here:
// enrollment authenticates with the token in the body, reports with the
// agent bearer token, everything else is public by design.
func (m *Module) RegisterRootRoutes(r chi.Router) {
	r.Get(protocol.PathInstall, m.handleInstallScript)
	r.Get(protocol.PathVersion, m.handleVersion)
	r.Get(protocol.PathChecksums, m.handleChecksums)
	r.Get(protocol.PathDownload+"/{os}/{arch}/{binary}", m.handleDownload)
	r.With(m.enrollLimiter.Middleware(ratelimit.ByClientIP)).
		Post(protocol.PathEnroll, httpx.H(m.handleEnroll))
	r.Post(protocol.PathReport, httpx.H(m.handleReport))
	r.Get(protocol.PathUpdate, httpx.H(m.handleUpdateCheck))
}
