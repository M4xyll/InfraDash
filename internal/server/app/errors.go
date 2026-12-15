package app

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/infradash/infradash/internal/server/httpx"
)

// apiNotFound answers unknown API routes with the JSON error envelope.
func apiNotFound(w http.ResponseWriter, r *http.Request) {
	httpx.WriteError(w, r, httpx.NewError(http.StatusNotFound, httpx.CodeNotFound, "Route not found"))
}

// methodNotAllowed answers 405 with the Allow header computed from the
// route tree.
func methodNotAllowed(w http.ResponseWriter, r *http.Request) {
	if allow := allowedMethods(r); allow != "" {
		w.Header().Set("Allow", allow)
	}
	httpx.WriteError(w, r, httpx.NewError(http.StatusMethodNotAllowed, httpx.CodeBadRequest, "Method not allowed"))
}

// allowedMethods lists the methods routed for the request path. chi keeps the
// root router in the routing context, so the full path is matched from the
// root (through mounted sub-routers).
func allowedMethods(r *http.Request) string {
	rctx := chi.RouteContext(r.Context())
	if rctx == nil || rctx.Routes == nil {
		return ""
	}
	path := r.URL.RawPath
	if path == "" {
		path = r.URL.Path
	}
	var allow []string
	for _, m := range []string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		if rctx.Routes.Find(chi.NewRouteContext(), m, path) != "" {
			allow = append(allow, m)
		}
	}
	return strings.Join(allow, ", ")
}

// rootNotFound serves the SPA for GET/HEAD requests outside /api and answers
// JSON 404 for everything else, so API clients never receive HTML.
func rootNotFound(spa http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && !isAPIPath(r.URL.Path) {
			spa.ServeHTTP(w, r)
			return
		}
		apiNotFound(w, r)
	}
}

func isAPIPath(p string) bool {
	return p == "/api" || strings.HasPrefix(p, "/api/")
}
