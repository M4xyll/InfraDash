package telemetry

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/M4xyll/InfraDash/internal/server/auth/authtest"
	"github.com/M4xyll/InfraDash/pkg/protocol"
)

// updateCall sends a GET /api/agent/v1/update like the agent does.
func (h *harness) updateCall(bearer, query string) *authtest.Response {
	h.t.Helper()
	req := httptest.NewRequest(http.MethodGet, protocol.PathUpdate+query, nil)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	req.Header.Set(authtest.ClientIPHeader, authtest.DefaultClientIP)
	rec := httptest.NewRecorder()
	h.h.ServeHTTP(rec, req)
	return &authtest.Response{Status: rec.Code, Header: rec.Header(), Body: rec.Body.Bytes()}
}

// writeDist deploys a file in the harness dist directory, as the release
// workflow would. Returns its name.
func (h *harness) writeDist(name string, data []byte) string {
	h.t.Helper()
	if err := os.WriteFile(filepath.Join(h.mod.cfg.DistDir, name), data, 0o644); err != nil {
		h.t.Fatal(err)
	}
	return name
}

func TestUpdateCheck(t *testing.T) {
	h := newHarness(t)
	tok := h.createToken(map[string]any{})
	ag := h.enroll(enrollRequest(tok.Secret, "srv-update"), "192.0.2.70")

	// No dist binary deployed yet: 404, not an error.
	h.updateCall(ag.AgentToken, "?os=linux&arch=amd64").Expect(t, http.StatusNotFound)

	binary := []byte("fake-agent-binary")
	name := h.writeDist(protocol.ArtifactName("linux", "amd64", "infradash-agent"), binary)
	sum := sha256.Sum256(binary)
	checksums := hex.EncodeToString(sum[:]) + "  " + name + "\n"
	h.writeDist(checksumsFile, []byte(checksums))

	var out protocol.UpdateInfo
	h.updateCall(ag.AgentToken, "?os=linux&arch=amd64").Expect(t, http.StatusOK).JSON(t, &out)
	if out.Version == "" {
		t.Fatalf("version is empty: %+v", out)
	}
	if out.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("sha256 = %q, want %q", out.SHA256, hex.EncodeToString(sum[:]))
	}
	if out.Size != int64(len(binary)) {
		t.Fatalf("size = %d, want %d", out.Size, len(binary))
	}
	wantURL := testPublicURL + protocol.PathDownload + "/linux/amd64/infradash-agent"
	if out.DownloadURL != wantURL {
		t.Fatalf("download_url = %q, want %q", out.DownloadURL, wantURL)
	}
	if out.ProtocolVersion != protocol.Version {
		t.Fatalf("protocol_version = %d, want %d", out.ProtocolVersion, protocol.Version)
	}

	// An unsupported platform is a 404.
	h.updateCall(ag.AgentToken, "?os=plan9&arch=mips").Expect(t, http.StatusNotFound)

	// Missing and malformed tokens are 401.
	for name, bearer := range map[string]string{
		"none":   "",
		"broken": "not-a-token",
	} {
		if res := h.updateCall(bearer, "?os=linux&arch=amd64"); res.Status != http.StatusUnauthorized {
			t.Fatalf("%s: status = %d, want 401", name, res.Status)
		}
	}
}
