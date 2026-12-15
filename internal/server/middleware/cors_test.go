package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDevCORS(t *testing.T) {
	called := false
	h := DevCORS(DevOrigins)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))

	// Preflight from the dev server.
	r := httptest.NewRequest(http.MethodOptions, "/api/v1/assets", nil)
	r.Header.Set("Origin", "http://localhost:5173")
	r.Header.Set("Access-Control-Request-Method", "PATCH")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusNoContent || called {
		t.Fatalf("preflight: status %d, called %v", rec.Code, called)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" ||
		rec.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("missing CORS headers: %v", rec.Header())
	}

	// Unknown origin: no CORS headers, request passes through.
	r = httptest.NewRequest(http.MethodGet, "/api/v1/assets", nil)
	r.Header.Set("Origin", "https://evil.test")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if !called || rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("unknown origin must not be reflected: %v", rec.Header())
	}
}
