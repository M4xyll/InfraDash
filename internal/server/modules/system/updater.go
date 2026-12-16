// In-app updates: the server proxies the update sidecar (deploy/updater),
// the only component allowed to talk to the Docker socket. The sidecar pins
// the requested release in deploy/.env and rolls the infradash service.
package system

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/M4xyll/InfraDash/internal/server/audit"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// sidecarTimeout bounds calls to the update sidecar: applying returns as soon
// as the job is accepted (the job itself runs server-side for minutes).
const sidecarTimeout = 10 * time.Second

// versionRE is the strict shape of a release version, with optional leading v.
var versionRE = regexp.MustCompile(`^v?[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]+)?$`)

// jobIDRE is the shape of a sidecar job id (hex random or a unix-nano fallback).
var jobIDRE = regexp.MustCompile(`^[A-Za-z0-9]{1,64}$`)

// sidecarUpdateRequest is the sidecar's POST /v1/update body.
type sidecarUpdateRequest struct {
	Image string `json:"image"`
}

// sidecarJob is the sidecar's job representation (deploy/updater jobSnapshot).
type sidecarJob struct {
	ID         string     `json:"id"`
	Image      string     `json:"image"`
	Status     string     `json:"status"`
	Log        []string   `json:"log"`
	Error      string     `json:"error,omitempty"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

// updaterEnabled reports whether the sidecar is configured.
func (m *Module) updaterEnabled() bool { return m.updaterURL != "" && m.updaterToken != "" }

// sidecarClient returns a client for one sidecar call.
func (m *Module) sidecarCall(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = strings.NewReader(string(raw))
	}
	req, err := http.NewRequestWithContext(ctx, method, m.updaterURL+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+m.updaterToken)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return m.updaterHTTP.Do(req)
}

// handleUpdateStatus reports whether in-app updates are available.
//
//	GET /updates/status    settings:write
func (m *Module) handleUpdateStatus(w http.ResponseWriter, _ *http.Request) error {
	httpx.OK(w, map[string]any{
		"enabled": m.updaterEnabled(),
		"version": m.version,
		"image":   m.updateImage,
	})
	return nil
}

// handleUpdateApply starts an update towards the requested version.
//
//	POST /updates/apply    settings:write    {"version": "3.2.0", "force": false}
func (m *Module) handleUpdateApply(w http.ResponseWriter, r *http.Request) error {
	if !m.updaterEnabled() {
		return httpx.Conflict("In-app updates are not configured on this instance (INFRADASH_UPDATER_URL is unset)")
	}
	var body struct {
		Version string `json:"version"`
		Force   bool   `json:"force"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		return err
	}
	if !versionRE.MatchString(body.Version) {
		return httpx.FieldError("version", "must be a release version like 3.2.0")
	}
	version := strings.TrimPrefix(body.Version, "v")
	switch cmp := compareVersions(version, m.version); {
	case cmp < 0 && !body.Force:
		return httpx.Conflict(fmt.Sprintf("version %s is older than the running %s (repeat with force to reinstall)", version, m.version))
	case cmp == 0 && !body.Force:
		return httpx.Conflict(fmt.Sprintf("version %s is already running (repeat with force to reinstall)", version))
	}

	ctx, cancel := context.WithTimeout(r.Context(), sidecarTimeout)
	defer cancel()
	resp, err := m.sidecarCall(ctx, http.MethodPost, "/v1/update",
		sidecarUpdateRequest{Image: m.updateImage + ":" + version})
	if err != nil {
		return httpx.Internal(fmt.Errorf("update sidecar unreachable: %w", err))
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusConflict:
		return httpx.Conflict("an update is already running")
	case resp.StatusCode == http.StatusUnprocessableEntity:
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return httpx.BadRequest(strings.TrimSpace(string(raw)))
	case resp.StatusCode != http.StatusAccepted:
		return httpx.Internal(fmt.Errorf("update sidecar returned %d", resp.StatusCode))
	}
	var accepted struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<10)).Decode(&accepted); err != nil || accepted.ID == "" {
		return httpx.Internal(errors.New("update sidecar returned no job id"))
	}
	if m.audit != nil {
		m.audit.Log(r.Context(), audit.Entry{
			Action:     "server.update",
			TargetType: "server",
			TargetID:   version,
			Metadata:   map[string]any{"image": m.updateImage + ":" + version, "force": body.Force},
		})
	}
	httpx.OK(w, map[string]string{"job_id": accepted.ID})
	return nil
}

// handleUpdateJob proxies the sidecar's job status.
//
//	GET /updates/jobs/{id}    settings:write
func (m *Module) handleUpdateJob(w http.ResponseWriter, r *http.Request) error {
	if !m.updaterEnabled() {
		return httpx.NotFound("update job")
	}
	id := r.PathValue("id")
	if !jobIDRE.MatchString(id) {
		return httpx.NotFound("update job")
	}
	ctx, cancel := context.WithTimeout(r.Context(), sidecarTimeout)
	defer cancel()
	resp, err := m.sidecarCall(ctx, http.MethodGet, "/v1/jobs/"+id, nil)
	if err != nil {
		// The app itself may be restarting during the update; callers poll
		// through it, so a failed probe is reported as unavailable, not fatal.
		return httpx.NewError(http.StatusServiceUnavailable, "updater_unavailable",
			"update sidecar unreachable (the server may be restarting)")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return httpx.NotFound("update job")
	}
	if resp.StatusCode != http.StatusOK {
		return httpx.Internal(fmt.Errorf("update sidecar returned %d", resp.StatusCode))
	}
	var job sidecarJob
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&job); err != nil {
		return httpx.Internal(errors.New("invalid sidecar job payload"))
	}
	httpx.OK(w, job)
	return nil
}

// compareVersions compares two "MAJOR.MINOR.PATCH[-pre]" strings numerically.
// Pre-release sorts before the release (semver); unknown shapes compare equal
// and let the caller decide (it has the force flag).
func compareVersions(a, b string) int {
	na, pra := splitPrerelease(a)
	nb, prb := splitPrerelease(b)
	for i := range 3 {
		if d := na[i] - nb[i]; d != 0 {
			return sign(d)
		}
	}
	switch {
	case pra == prb:
		return 0
	case pra == "":
		return 1 // release > pre-release
	case prb == "":
		return -1
	}
	pa, pb := strings.Split(pra, "."), strings.Split(prb, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		x, xa := atoiSafe(pa[i])
		y, ya := atoiSafe(pb[i])
		switch {
		case xa && ya:
			if d := x - y; d != 0 {
				return sign(d)
			}
		case xa:
			return 1 // numeric identifiers sort above alphanumeric
		case ya:
			return -1
		default:
			if d := strings.Compare(pa[i], pb[i]); d != 0 {
				return sign(int64(d))
			}
		}
	}
	return sign(int64(len(pa) - len(pb)))
}

// splitPrerelease splits "1.2.3-rc.1" into ([1 2 3], "rc.1").
func splitPrerelease(v string) ([3]int64, string) {
	var n [3]int64
	core, pre, _ := strings.Cut(v, "-")
	if i := strings.IndexByte(core, '+'); i >= 0 {
		core = core[:i]
	}
	parts := strings.Split(core, ".")
	for i := range 3 {
		if i < len(parts) {
			n[i], _ = strconv.ParseInt(parts[i], 10, 64)
		}
	}
	return n, pre
}

func atoiSafe(s string) (int64, bool) {
	if s == "" {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil
}

func sign(d int64) int {
	switch {
	case d < 0:
		return -1
	case d > 0:
		return 1
	default:
		return 0
	}
}
