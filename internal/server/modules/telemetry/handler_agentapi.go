package telemetry

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/M4xyll/InfraDash/internal/server/httpx"
	"github.com/M4xyll/InfraDash/internal/server/publicurl"
	"github.com/M4xyll/InfraDash/internal/server/secrets"
	"github.com/M4xyll/InfraDash/pkg/protocol"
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

// handleUpdateCheck serves GET /api/agent/v1/update?os=&arch= (bearer agent
// token): the agent build the server distributes for the requested platform,
// or 404 when no dist binary (or no checksum) is deployed.
func (m *Module) handleUpdateCheck(w http.ResponseWriter, r *http.Request) error {
	secret, ok := bearerToken(r)
	if !ok || !validTokenFormat(secret, protocol.AgentTokenPrefix) {
		return errAgentUnauthorized
	}
	if _, found, err := m.repo.agentByTokenHash(r.Context(), secrets.HashToken(secret)); err != nil {
		return err
	} else if !found {
		return errAgentUnauthorized
	}

	goos := r.URL.Query().Get("os")
	if goos == "" {
		goos = "linux"
	}
	arch := r.URL.Query().Get("arch")
	if arch == "" {
		arch = "amd64"
	}
	if _, ok := artifactFor(goos, arch, "infradash-agent"); !ok {
		return httpx.NotFound("Update")
	}
	var info InstallBinary
	for _, b := range m.distBinaries() {
		if b.OS == goos && b.Arch == arch && b.Binary == "infradash-agent" {
			info = b
			break
		}
	}
	if info.SHA256 == "" || info.Size == 0 {
		return httpx.NotFound("Update")
	}
	base, _ := publicurl.Resolve(r, m.cfg, m.settings)
	if base == "" {
		return httpx.Internal(errors.New("the public URL is not a safe absolute URL; set instance.public_url or INFRADASH_PUBLIC_URL"))
	}
	httpx.OK(w, protocol.UpdateInfo{
		Version:         m.cfg.Version,
		ProtocolVersion: protocol.Version,
		DownloadURL:     base + protocol.PathDownload + "/" + goos + "/" + arch + "/infradash-agent",
		SHA256:          info.SHA256,
		Size:            info.Size,
	})
	return nil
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
