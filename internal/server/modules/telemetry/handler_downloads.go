package telemetry

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/publicurl"
)

// handleInstallScript serves GET /install.sh with the server URL baked in.
// When the URL cannot be embedded safely the script is refused (500) rather
// than served with a guessed or dangerous value.
func (m *Module) handleInstallScript(w http.ResponseWriter, r *http.Request) {
	serverURL, _ := publicurl.Resolve(r, m.cfg, m.settings)
	body, err := renderInstallScript(m.installScript, serverURL)
	if err != nil {
		m.log.ErrorContext(r.Context(),
			"telemetry: refusing to serve install.sh: the public URL is not shell-safe; set instance.public_url or INFRADASH_PUBLIC_URL")
		httpx.WriteError(w, r, httpx.Internal(err))
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/x-shellscript; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

// handleChecksums serves GET /api/agent/v1/download/checksums.txt.
func (m *Module) handleChecksums(w http.ResponseWriter, r *http.Request) {
	m.serveDistFile(w, r, checksumsFile, "text/plain; charset=utf-8", "")
}

// handleDownload serves GET /api/agent/v1/download/{os}/{arch}/{binary}.
func (m *Module) handleDownload(w http.ResponseWriter, r *http.Request) {
	binary := chi.URLParam(r, "binary")
	name, ok := artifactFor(chi.URLParam(r, "os"), chi.URLParam(r, "arch"), binary)
	if !ok {
		httpx.WriteError(w, r, httpx.NotFound("Binary"))
		return
	}
	m.serveDistFile(w, r, name, "application/octet-stream", `attachment; filename="`+binary+`"`)
}

// serveDistFile streams a regular file of the dist directory (Range and
// conditional requests included), or answers a JSON 404.
func (m *Module) serveDistFile(w http.ResponseWriter, r *http.Request, name, contentType, disposition string) {
	path := m.distPath(name)
	if path == "" {
		httpx.WriteError(w, r, httpx.NotFound("File"))
		return
	}
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			httpx.WriteError(w, r, httpx.NotFound("File"))
			return
		}
		httpx.WriteError(w, r, httpx.Internal(err))
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		httpx.WriteError(w, r, httpx.NotFound("File"))
		return
	}
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("Cache-Control", "no-cache")
	if disposition != "" {
		h.Set("Content-Disposition", disposition)
	}
	http.ServeContent(w, r, name, st.ModTime(), f)
}
