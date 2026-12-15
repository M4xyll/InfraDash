package telemetry

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/secrets"
	"github.com/infradash/infradash/pkg/protocol"
)

const (
	// agentRequestTimeout bounds enroll/report processing (root routes do
	// not get the /api/v1 timeout).
	agentRequestTimeout = 30 * time.Second
	// maxEnrollBytes bounds an enrollment request (decompressed).
	maxEnrollBytes = 1 << 20
)

// versionResponse is the body of GET /api/agent/v1/version.
type versionResponse struct {
	Version         string `json:"version"`
	ProtocolVersion int    `json:"protocol_version"`
}

// handleVersion serves GET /api/agent/v1/version. Installers compare the
// Date header with their clock to warn about skew, so it is always set
// explicitly from the server clock.
func (m *Module) handleVersion(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Date", m.now().UTC().Format(http.TimeFormat))
	httpx.OK(w, versionResponse{Version: m.cfg.Version, ProtocolVersion: protocol.Version})
}

// handleEnroll serves POST /api/agent/v1/enroll (rate limited per IP by the
// route).
func (m *Module) handleEnroll(w http.ResponseWriter, r *http.Request) error {
	ctx, cancel := context.WithTimeout(r.Context(), agentRequestTimeout)
	defer cancel()
	data, err := readAgentBody(w, r, maxEnrollBytes)
	if err != nil {
		return err
	}
	var req protocol.EnrollRequest
	if err := decodeAgentJSON(data, &req); err != nil {
		return err
	}
	resp, err := m.enroll(ctx, &req)
	if err != nil {
		return err
	}
	httpx.Created(w, resp)
	return nil
}

var errAgentUnauthorized = httpx.Unauthorized("Invalid or revoked agent token")

// handleReport serves POST /api/agent/v1/report. Cheap checks (token, rate)
// run before the body is read so a flood costs as little as possible.
func (m *Module) handleReport(w http.ResponseWriter, r *http.Request) error {
	ctx, cancel := context.WithTimeout(r.Context(), agentRequestTimeout)
	defer cancel()

	secret, ok := bearerToken(r)
	if !ok || !validTokenFormat(secret, protocol.AgentTokenPrefix) {
		return errAgentUnauthorized
	}
	ag, found, err := m.repo.agentByTokenHash(ctx, secrets.HashToken(secret))
	if err != nil {
		return err
	}
	if !found {
		return errAgentUnauthorized
	}
	if allowed, wait := m.reportLimiter.allow(ag.ID, ag.ReportInterval, m.now()); !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(math.Ceil(wait.Seconds())))))
		return httpx.RateLimited()
	}

	data, err := readAgentBody(w, r, protocol.MaxReportBytes)
	if err != nil {
		return err
	}
	var rep protocol.Report
	if err := decodeAgentJSON(data, &rep); err != nil {
		return err
	}
	if !protocolSupported(rep.ProtocolVersion) {
		return errUnsupportedProtocol()
	}
	if err := checkInventoryLimits(rep.Inventory); err != nil {
		return err
	}
	trimLiveLists(&rep)

	resp, err := m.ingest(ctx, &ag, &rep, httpx.ClientIPString(r.Context()))
	if err != nil {
		return err
	}
	httpx.OK(w, resp)
	return nil
}

// bearerToken extracts the token of an "Authorization: Bearer" header.
func bearerToken(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	const prefix = "bearer "
	if len(h) <= len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return "", false
	}
	return strings.TrimSpace(h[len(prefix):]), true
}
