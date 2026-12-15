package app

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/go-chi/chi/v5"

	"github.com/infradash/infradash/internal/server/config"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
	"github.com/infradash/infradash/internal/server/webui"
)

// fakeAuth authenticates "Authorization: Bearer good" and records which
// middlewares ran.
type fakeAuth struct{ csrfRan, mfaRan bool }

func (f *fakeAuth) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer good" {
			p := &identity.Principal{UserID: "u1", Username: "alice", Permissions: []string{identity.PermAssetsRead}, AuthMethod: identity.MethodAPIToken}
			r = r.WithContext(identity.WithPrincipal(r.Context(), p))
		}
		next.ServeHTTP(w, r)
	})
}

func (f *fakeAuth) Enforce2FASetup(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mfaRan = true
		next.ServeHTTP(w, r)
	})
}

func (f *fakeAuth) CSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.csrfRan = true
		next.ServeHTTP(w, r)
	})
}

// fakeModule exercises the three route kinds.
type fakeModule struct{}

func (fakeModule) Name() string { return "fake" }
func (fakeModule) RegisterRoutes(r chi.Router) {
	r.With(identity.Require(identity.PermAssetsRead)).Get("/things", func(w http.ResponseWriter, r *http.Request) {
		httpx.OK(w, map[string]string{"user": identity.FromContext(r.Context()).Username})
	})
	r.Post("/things", func(w http.ResponseWriter, r *http.Request) { httpx.NoContent(w) })
}
func (fakeModule) RegisterPublicAPIRoutes(r chi.Router) {
	r.Get("/open", func(w http.ResponseWriter, r *http.Request) { httpx.OK(w, map[string]bool{"open": true}) })
}
func (fakeModule) RegisterRootRoutes(r chi.Router) {
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) { httpx.OK(w, map[string]string{"status": "ok"}) })
}

var (
	_ core.PublicAPIRoutes = fakeModule{}
	_ core.RootRoutes      = fakeModule{}
)

func testRouter(t *testing.T) (http.Handler, *fakeAuth) {
	t.Helper()
	spa, err := webui.NewFromFS(fstest.MapFS{"index.html": {Data: []byte("<!doctype html><p>spa</p>")}})
	if err != nil {
		t.Fatal(err)
	}
	fa := &fakeAuth{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return newRouter(&config.Config{}, log, fa, []core.Module{fakeModule{}}, spa), fa
}

func request(h http.Handler, method, path string, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	r.RemoteAddr = "192.0.2.1:1234"
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("expected JSON error, got %q", rec.Body.String())
	}
	return body.Error.Code
}

func TestRouterAPIRouting(t *testing.T) {
	h, fa := testRouter(t)
	auth := map[string]string{"Authorization": "Bearer good"}

	if rec := request(h, http.MethodGet, "/api/v1/things", nil); rec.Code != http.StatusUnauthorized || errorCode(t, rec) != "unauthorized" {
		t.Fatalf("private route without auth: %d %s", rec.Code, rec.Body.String())
	}
	rec := request(h, http.MethodGet, "/api/v1/things", auth)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "alice") {
		t.Fatalf("private route with auth: %d %s", rec.Code, rec.Body.String())
	}
	if !fa.csrfRan || !fa.mfaRan {
		t.Fatal("private routes must run Enforce2FASetup and CSRF")
	}
	if rec := request(h, http.MethodGet, "/api/v1/open", nil); rec.Code != http.StatusOK {
		t.Fatalf("public route: %d", rec.Code)
	}
	rec = request(h, http.MethodGet, "/api/v1/nope", auth)
	if rec.Code != http.StatusNotFound || errorCode(t, rec) != "not_found" {
		t.Fatalf("unknown API route must be JSON 404: %d %s", rec.Code, rec.Body.String())
	}
	if rec := request(h, http.MethodGet, "/api/v1", nil); rec.Code != http.StatusNotFound || errorCode(t, rec) != "not_found" {
		t.Fatalf("API root must be JSON 404: %d", rec.Code)
	}
	rec = request(h, http.MethodDelete, "/api/v1/things", auth)
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET, POST" {
		t.Fatalf("405 expected with Allow, got %d %q", rec.Code, rec.Header().Get("Allow"))
	}
	if rec := request(h, http.MethodGet, "/api/agent/v1/unknown", nil); rec.Code != http.StatusNotFound || errorCode(t, rec) != "not_found" {
		t.Fatalf("non-v1 API paths must not reach the SPA: %d", rec.Code)
	}
}

// A cookie-authenticated request to a public route (e.g. POST /auth/login
// from a signed-in browser) must be CSRF-checked too; the mandatory-2FA gate
// only applies to private routes.
func TestRouterCSRFCoversPublicRoutes(t *testing.T) {
	h, fa := testRouter(t)
	if rec := request(h, http.MethodGet, "/api/v1/open", nil); rec.Code != http.StatusOK {
		t.Fatalf("public route: %d", rec.Code)
	}
	if !fa.csrfRan {
		t.Fatal("public API routes must run CSRF")
	}
	if fa.mfaRan {
		t.Fatal("public API routes must not run Enforce2FASetup")
	}
}

func TestRouterOriginCheck(t *testing.T) {
	h, _ := testRouter(t)
	rec := request(h, http.MethodPost, "/api/v1/things", map[string]string{
		"Authorization": "Bearer good",
		"Origin":        "https://evil.test",
	})
	if rec.Code != http.StatusForbidden || errorCode(t, rec) != "forbidden" {
		t.Fatalf("cross-origin POST: %d %s", rec.Code, rec.Body.String())
	}
	rec = request(h, http.MethodPost, "/api/v1/things", map[string]string{
		"Authorization": "Bearer good",
		"Origin":        "http://example.com", // httptest default Host
	})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("same-origin POST: %d %s", rec.Code, rec.Body.String())
	}
}

func TestRouterRootAndSPA(t *testing.T) {
	h, _ := testRouter(t)
	rec := request(h, http.MethodGet, "/servers", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "spa") {
		t.Fatalf("SPA fallback: %d %s", rec.Code, rec.Body.String())
	}
	for _, hdr := range []string{"Content-Security-Policy", "X-Content-Type-Options", "X-Request-ID"} {
		if rec.Header().Get(hdr) == "" {
			t.Errorf("missing %s", hdr)
		}
	}
	if rec := request(h, http.MethodPost, "/servers", nil); rec.Code != http.StatusNotFound || errorCode(t, rec) != "not_found" {
		t.Fatalf("non-GET outside API must be JSON 404: %d", rec.Code)
	}
	if rec := request(h, http.MethodGet, "/healthz", nil); rec.Code != http.StatusOK {
		t.Fatalf("root route: %d", rec.Code)
	}
	rec = request(h, http.MethodPost, "/healthz", nil)
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET" {
		t.Fatalf("root 405: %d %q", rec.Code, rec.Header().Get("Allow"))
	}
}

func TestRouterAPITimeoutApplied(t *testing.T) {
	spa, _ := webui.NewFromFS(fstest.MapFS{"index.html": {Data: []byte("x")}})
	var hasDeadline bool
	mod := deadlineModule{seen: &hasDeadline}
	h := newRouter(&config.Config{}, slog.New(slog.NewTextHandler(io.Discard, nil)), &fakeAuth{}, []core.Module{mod}, spa)
	request(h, http.MethodGet, "/api/v1/deadline", nil)
	if !hasDeadline {
		t.Fatal("API requests must carry a deadline")
	}
}

type deadlineModule struct{ seen *bool }

func (deadlineModule) Name() string              { return "deadline" }
func (deadlineModule) RegisterRoutes(chi.Router) {}
func (m deadlineModule) RegisterPublicAPIRoutes(r chi.Router) {
	r.Get("/deadline", func(w http.ResponseWriter, r *http.Request) {
		_, *m.seen = r.Context().Deadline()
	})
}
