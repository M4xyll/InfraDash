package webui

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/infradash/infradash/internal/server/httpx"
)

const (
	indexFile = "index.html"
	// staticPrefix is the Vite build.assetsDir (web/vite.config.ts): hashed
	// build output, cached forever. It is not Vite's default "assets/"
	// because /assets/<uuid> is the SPA's asset detail route.
	staticPrefix    = "static/"
	immutableCache  = "public, max-age=31536000, immutable"
	revalidateCache = "no-cache"
)

// Handler serves the embedded SPA. It is safe for concurrent use.
type Handler struct {
	fsys fs.FS
	// etags indexes every servable file (slash-separated path relative to the
	// build root) with its strong ETag, computed once at startup.
	etags map[string]string
}

// New returns the handler for the embedded build.
func New() (*Handler, error) {
	fsys, err := distFS()
	if err != nil {
		return nil, err
	}
	return NewFromFS(fsys)
}

// NewFromFS returns a handler serving fsys (tests, or a build on disk). The
// tree must contain index.html. Hidden files (".gitkeep"...) are skipped.
func NewFromFS(fsys fs.FS) (*Handler, error) {
	h := &Handler{fsys: fsys, etags: map[string]string{}}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != "." && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		etag, err := hashFile(fsys, p)
		if err != nil {
			return err
		}
		h.etags[p] = etag
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("webui: load build: %w", err)
	}
	if _, ok := h.etags[indexFile]; !ok {
		return nil, errors.New("webui: build has no index.html")
	}
	return h, nil
}

// hashFile returns a strong ETag derived from the SHA-256 of the file.
func hashFile(fsys fs.FS, name string) (string, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return "", err
	}
	return `"` + base64.RawURLEncoding.EncodeToString(sum.Sum(nil)[:18]) + `"`, nil
}

// ServeHTTP implements http.Handler.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		httpx.WriteError(w, r, httpx.NewError(http.StatusMethodNotAllowed, httpx.CodeBadRequest, "Method not allowed"))
		return
	}
	name, ok := h.resolve(r.URL.Path)
	if !ok {
		httpx.WriteError(w, r, httpx.NotFound(""))
		return
	}
	if err := h.serveFile(w, r, name); err != nil {
		httpx.WriteError(w, r, err)
	}
}

// resolve maps a URL path to a file of the build, applying the SPA fallback.
// ok is false when the request must be answered with 404.
func (h *Handler) resolve(urlPath string) (string, bool) {
	clean := path.Clean("/" + urlPath)
	if clean == "/api" || strings.HasPrefix(clean, "/api/") {
		return "", false
	}
	name := strings.TrimPrefix(clean, "/")
	if name == "" {
		return indexFile, true
	}
	for _, seg := range strings.Split(name, "/") {
		if strings.HasPrefix(seg, ".") {
			return "", false
		}
	}
	if _, ok := h.etags[name]; ok {
		return name, true
	}
	// A missing path with an extension, or anything under the build output
	// directory, is a missing file (a stale hashed chunk, a typo...):
	// answering index.html would make the browser parse HTML as JS/CSS.
	// Other extension-less paths are client-side routes (/assets/<uuid>...).
	if path.Ext(name) != "" || name+"/" == staticPrefix || strings.HasPrefix(name, staticPrefix) {
		return "", false
	}
	return indexFile, true
}

func (h *Handler) serveFile(w http.ResponseWriter, r *http.Request, name string) error {
	f, err := h.fsys.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	content, ok := f.(io.ReadSeeker)
	if !ok {
		// Embedded files are seekable; this path only serves exotic fs.FS.
		data, err := io.ReadAll(f)
		if err != nil {
			return err
		}
		content = bytes.NewReader(data)
	}

	hdr := w.Header()
	hdr.Set("Content-Type", contentType(name))
	hdr.Set("ETag", h.etags[name])
	if strings.HasPrefix(name, staticPrefix) {
		hdr.Set("Cache-Control", immutableCache)
	} else {
		hdr.Set("Cache-Control", revalidateCache)
	}
	// ServeContent handles HEAD, Range and If-None-Match requests.
	http.ServeContent(w, r, name, time.Time{}, content)
	return nil
}
