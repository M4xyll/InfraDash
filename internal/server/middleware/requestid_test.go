package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestID(t *testing.T) {
	tests := []struct {
		name     string
		incoming string
		keep     bool
	}{
		{"absent", "", false},
		{"valid", "abc-DEF_123", true},
		{"max length", strings.Repeat("a", 64), true},
		{"too long", strings.Repeat("a", 65), false},
		{"invalid chars", "abc def", false},
		{"injection", "abc\"}{", false},
		{"unicode", "réquest", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var seen string
			h := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				seen = RequestIDFromContext(r.Context())
			}))
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.incoming != "" {
				req.Header.Set(RequestIDHeader, tt.incoming)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if got := rec.Header().Get(RequestIDHeader); got != seen {
				t.Fatalf("response header %q != context %q", got, seen)
			}
			if tt.keep && seen != tt.incoming {
				t.Fatalf("expected incoming id to be kept, got %q", seen)
			}
			if !tt.keep {
				if seen == tt.incoming || !validRequestID(seen) {
					t.Fatalf("expected a fresh valid id, got %q", seen)
				}
			}
		})
	}
}

func TestNewRequestIDUnique(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		id := newRequestID()
		if seen[id] {
			t.Fatalf("duplicate id %q", id)
		}
		if !validRequestID(id) {
			t.Fatalf("generated id %q is not valid", id)
		}
		seen[id] = true
	}
}
