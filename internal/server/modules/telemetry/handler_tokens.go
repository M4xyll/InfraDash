package telemetry

import (
	"net/http"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/publicurl"
	"github.com/infradash/infradash/pkg/protocol"
)

// handleListEnrollmentTokens serves GET /agents/enrollment-tokens?include_inactive.
func (m *Module) handleListEnrollmentTokens(w http.ResponseWriter, r *http.Request) error {
	inactive, err := httpx.QueryBool(r, "include_inactive")
	if err != nil {
		return err
	}
	items, err := m.repo.listTokens(r.Context(), inactive != nil && *inactive, m.now().UTC())
	if err != nil {
		return err
	}
	httpx.OK(w, httpx.NewItems(items))
	return nil
}

// handleCreateEnrollmentToken serves POST /agents/enrollment-tokens.
func (m *Module) handleCreateEnrollmentToken(w http.ResponseWriter, r *http.Request) error {
	var in createTokenRequest
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		return err
	}
	serverURL, _ := publicurl.Resolve(r, m.cfg, m.settings)
	out, err := m.createToken(r.Context(), serverURL, &in)
	if err != nil {
		return err
	}
	httpx.Created(w, out)
	return nil
}

// handleRevokeEnrollmentToken serves DELETE /agents/enrollment-tokens/{id}.
func (m *Module) handleRevokeEnrollmentToken(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := m.revokeToken(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// handleInstallInfo serves GET /agents/install-info.
func (m *Module) handleInstallInfo(w http.ResponseWriter, r *http.Request) error {
	serverURL, _ := publicurl.Resolve(r, m.cfg, m.settings)
	scriptURL := ""
	if serverURL != "" {
		scriptURL = serverURL + protocol.PathInstall
	}
	httpx.OK(w, InstallInfo{
		ServerURL: serverURL, ScriptURL: scriptURL, Version: m.cfg.Version, Binaries: m.distBinaries(),
	})
	return nil
}
