package system

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

type fakePinger struct {
	err      error
	deadline time.Duration
}

func (f *fakePinger) Ping(ctx context.Context) error {
	if d, ok := ctx.Deadline(); ok {
		f.deadline = time.Until(d)
	}
	return f.err
}

func router(m *Module) http.Handler {
	r := chi.NewRouter()
	m.RegisterRootRoutes(r)
	r.Route("/api/v1", m.RegisterPublicAPIRoutes)
	return r
}

func get(h http.Handler, method, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestHealthz(t *testing.T) {
	h := router(&Module{db: &fakePinger{err: errors.New("down")}, version: "1.2.3"})
	rec := get(h, http.MethodGet, "/healthz")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"status":"ok"}` {
		t.Fatalf("healthz = %d %s", rec.Code, rec.Body.String())
	}
	if rec := get(h, http.MethodHead, "/healthz"); rec.Code != http.StatusOK {
		t.Fatalf("HEAD healthz = %d", rec.Code)
	}
}

func TestReadyz(t *testing.T) {
	p := &fakePinger{}
	h := router(&Module{db: p})
	rec := get(h, http.MethodGet, "/readyz")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"status":"ok"}` {
		t.Fatalf("readyz = %d %s", rec.Code, rec.Body.String())
	}
	if p.deadline <= 0 || p.deadline > readyTimeout {
		t.Fatalf("ping deadline %v not bounded by %v", p.deadline, readyTimeout)
	}

	p.err = errors.New("connection refused")
	rec = get(h, http.MethodGet, "/readyz")
	if rec.Code != http.StatusServiceUnavailable || strings.TrimSpace(rec.Body.String()) != `{"status":"unavailable"}` {
		t.Fatalf("readyz down = %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "refused") {
		t.Fatal("internal error leaked")
	}
}

func TestVersion(t *testing.T) {
	h := router(&Module{db: &fakePinger{}, version: "1.2.3"})
	rec := get(h, http.MethodGet, "/api/v1/version")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"version":"1.2.3"}` {
		t.Fatalf("version = %d %s", rec.Code, rec.Body.String())
	}
}
