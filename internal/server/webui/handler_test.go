package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func testHandler(t *testing.T) *Handler {
	t.Helper()
	h, err := NewFromFS(fstest.MapFS{
		"index.html":             {Data: []byte("<!doctype html><title>app</title>")},
		"favicon.svg":            {Data: []byte("<svg/>")},
		"static/index-abc123.js": {Data: []byte("console.log(1)")},
		"static/app-def456.css":  {Data: []byte("body{}")},
		"static/font.woff2":      {Data: []byte("wOF2")},
		".gitkeep":               {Data: nil},
		".secret/key":            {Data: []byte("x")},
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestHandlerServing(t *testing.T) {
	h := testHandler(t)
	tests := []struct {
		path, wantType, wantCache string
		wantStatus                int
		wantBody                  string
	}{
		{"/", "text/html; charset=utf-8", "no-cache", 200, "<!doctype html>"},
		{"/servers", "text/html; charset=utf-8", "no-cache", 200, "<!doctype html>"},
		{"/assets/0b5c3c3e-8f3a-4b8e-9d8e-3c0c1f6f7a10", "text/html; charset=utf-8", "no-cache", 200, "<!doctype html>"},
		{"/assets", "text/html; charset=utf-8", "no-cache", 200, "<!doctype html>"},
		{"/ipam/subnets/abc", "text/html; charset=utf-8", "no-cache", 200, "<!doctype html>"},
		{"/static/index-abc123.js", "text/javascript; charset=utf-8", "public, max-age=31536000, immutable", 200, "console.log(1)"},
		{"/static/app-def456.css", "text/css; charset=utf-8", "public, max-age=31536000, immutable", 200, "body{}"},
		{"/static/font.woff2", "font/woff2", "public, max-age=31536000, immutable", 200, "wOF2"},
		{"/favicon.svg", "image/svg+xml", "no-cache", 200, "<svg/>"},
		{"/static/missing-123.js", "", "", 404, ""},
		{"/static/no-extension", "", "", 404, ""},
		{"/static", "", "", 404, ""},
		{"/assets/missing-123.js", "", "", 404, ""},
		{"/robots.txt", "", "", 404, ""},
		{"/.gitkeep", "", "", 404, ""},
		{"/.secret/key", "", "", 404, ""},
		{"/api/v1/unknown", "", "", 404, ""},
		{"/api", "", "", 404, ""},
		{"/assets/../index.html", "text/html; charset=utf-8", "no-cache", 200, "<!doctype html>"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.URL.Path = tt.path
			h.ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantStatus != 200 {
				if !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
					t.Fatalf("404 must be JSON, got %q", rec.Header().Get("Content-Type"))
				}
				return
			}
			if got := rec.Header().Get("Content-Type"); got != tt.wantType {
				t.Errorf("Content-Type = %q, want %q", got, tt.wantType)
			}
			if got := rec.Header().Get("Cache-Control"); got != tt.wantCache {
				t.Errorf("Cache-Control = %q, want %q", got, tt.wantCache)
			}
			if !strings.HasPrefix(rec.Body.String(), tt.wantBody) {
				t.Errorf("body = %q", rec.Body.String())
			}
		})
	}
}

func TestHandlerIndexDirect(t *testing.T) {
	rec := httptest.NewRecorder()
	testHandler(t).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/index.html", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("status %d, cache %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
}

func TestHandlerETagAndHead(t *testing.T) {
	h := testHandler(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("missing ETag")
	}

	req := httptest.NewRequest(http.MethodGet, "/dashboard", nil)
	req.Header.Set("If-None-Match", etag)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotModified {
		t.Fatalf("expected 304, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/static/index-abc123.js", nil))
	if rec.Code != http.StatusOK || rec.Body.Len() != 0 || rec.Header().Get("Content-Length") != "14" {
		t.Fatalf("HEAD: status %d, body %q, length %q", rec.Code, rec.Body.String(), rec.Header().Get("Content-Length"))
	}
}

func TestHandlerRejectsOtherMethods(t *testing.T) {
	rec := httptest.NewRecorder()
	testHandler(t).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET, HEAD" {
		t.Fatalf("status %d, allow %q", rec.Code, rec.Header().Get("Allow"))
	}
}

func TestEmbeddedPlaceholder(t *testing.T) {
	h, err := New()
	if err != nil {
		t.Fatalf("embedded build must load: %v", err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<html") {
		t.Fatalf("placeholder not served: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/.gitkeep", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf(".gitkeep must not be served, got %d", rec.Code)
	}
}

func TestNewFromFSRequiresIndex(t *testing.T) {
	if _, err := NewFromFS(fstest.MapFS{"a.js": {Data: []byte("x")}}); err == nil {
		t.Fatal("expected an error without index.html")
	}
}
