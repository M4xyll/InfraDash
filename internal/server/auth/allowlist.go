package auth

import (
	"net/http"
	"path"
	"strings"
)

// apiBasePath is the prefix of every route behind Enforce2FASetup.
const apiBasePath = "/api/v1"

// mfaSetupRoute is one entry of the allow-list applied while a user must
// still enable 2FA (docs/api.md §1).
type mfaSetupRoute struct {
	path    string
	methods []string
	subtree bool // also allow exactly one extra segment ("/auth/sessions/{id}")
}

var mfaSetupAllowList = []mfaSetupRoute{
	{path: "/auth/me", methods: []string{http.MethodGet, http.MethodHead, http.MethodPatch}},
	{path: "/auth/logout", methods: []string{http.MethodPost}},
	{path: "/auth/password", methods: []string{http.MethodPost}},
	{path: "/auth/2fa/setup", methods: []string{http.MethodPost}},
	{path: "/auth/2fa/enable", methods: []string{http.MethodPost}},
	{path: "/auth/sessions", methods: []string{http.MethodGet, http.MethodHead, http.MethodDelete}, subtree: true},
	{path: "/settings/public", methods: []string{http.MethodGet, http.MethodHead}},
	{path: "/permissions", methods: []string{http.MethodGet, http.MethodHead}},
}

// allowedDuring2FASetup reports whether method+escapedPath is reachable by a
// user who must enable 2FA first. escapedPath must be the escaped request
// path (what the router matches on). Only canonical paths can match: any dot
// segment, duplicate or trailing slash, or encoded character denies, so no
// alternative spelling can smuggle another route through an allowed entry.
func allowedDuring2FASetup(method, escapedPath string) bool {
	if escapedPath == "" || path.Clean(escapedPath) != escapedPath || strings.Contains(escapedPath, "%") {
		return false
	}
	rel, ok := strings.CutPrefix(escapedPath, apiBasePath)
	if !ok || (rel != "" && rel[0] != '/') {
		return false
	}
	for _, rt := range mfaSetupAllowList {
		if !matchRoutePath(rt, rel) {
			continue
		}
		for _, m := range rt.methods {
			if m == method {
				return true
			}
		}
		return false
	}
	return false
}

func matchRoutePath(rt mfaSetupRoute, rel string) bool {
	if rel == rt.path {
		return true
	}
	if !rt.subtree {
		return false
	}
	rest, ok := strings.CutPrefix(rel, rt.path+"/")
	return ok && rest != "" && !strings.Contains(rest, "/")
}
