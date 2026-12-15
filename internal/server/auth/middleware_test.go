package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/infradash/infradash/internal/server/identity"
)

// serveWith runs mw with the given principal/session state and reports the
// status and error code.
func serveWith(mw func(http.Handler) http.Handler, r *http.Request, p *identity.Principal, st *sessionState) (int, string) {
	ctx := r.Context()
	if p != nil {
		ctx = identity.WithPrincipal(ctx, p)
	}
	if st != nil {
		ctx = withSessionState(ctx, st)
	}
	rec := httptest.NewRecorder()
	mw(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, r.WithContext(ctx))
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec.Code, body.Error.Code
}

func TestCSRF(t *testing.T) {
	env := newTestEnv(t)
	session := &identity.Principal{UserID: "u", AuthMethod: identity.MethodSession, SessionID: "s"}
	pending := &identity.Principal{UserID: "u", AuthMethod: identity.MethodSession, SessionID: "s", MFAPending: true}
	token := &identity.Principal{UserID: "u", AuthMethod: identity.MethodAPIToken, TokenID: "t"}
	st := &sessionState{csrfToken: "the-csrf-token"}

	req := func(method, header string) *http.Request {
		r := httptest.NewRequest(method, "/api/v1/users", nil)
		if header != "" {
			r.Header.Set(CSRFHeaderName, header)
		}
		return r
	}
	cases := []struct {
		name   string
		r      *http.Request
		p      *identity.Principal
		st     *sessionState
		status int
	}{
		{"anonymous POST passes", req(http.MethodPost, ""), nil, nil, 204},
		{"session GET passes", req(http.MethodGet, ""), session, st, 204},
		{"session HEAD passes", req(http.MethodHead, ""), session, st, 204},
		{"session POST without token", req(http.MethodPost, ""), session, st, 403},
		{"session PATCH wrong token", req(http.MethodPatch, "nope"), session, st, 403},
		{"session DELETE prefix of token", req(http.MethodDelete, "the-csrf"), session, st, 403},
		{"session PUT valid token", req(http.MethodPut, "the-csrf-token"), session, st, 204},
		{"session POST valid token", req(http.MethodPost, "the-csrf-token"), session, st, 204},
		{"session without state", req(http.MethodPost, "the-csrf-token"), session, nil, 403},
		{"bearer POST passes", req(http.MethodPost, ""), token, nil, 204},
		{"MFA pending POST passes", req(http.MethodPost, ""), pending, st, 204},
	}
	for _, c := range cases {
		status, code := serveWith(env.svc.CSRF, c.r, c.p, c.st)
		if status != c.status {
			t.Errorf("%s: status %d, want %d", c.name, status, c.status)
		}
		if status == 403 && code != "forbidden" {
			t.Errorf("%s: code %q", c.name, code)
		}
	}
}

func TestEnforce2FASetup(t *testing.T) {
	env := newTestEnv(t)
	must := &identity.Principal{UserID: "u", AuthMethod: identity.MethodSession, MustSetup2FA: true}
	ok := &identity.Principal{UserID: "u", AuthMethod: identity.MethodSession}

	status, code := serveWith(env.svc.Enforce2FASetup, httptest.NewRequest(http.MethodGet, "/api/v1/assets", nil), must, nil)
	if status != http.StatusForbidden || code != "mfa_required" {
		t.Fatalf("got %d %q", status, code)
	}
	if status, _ := serveWith(env.svc.Enforce2FASetup, httptest.NewRequest(http.MethodGet, "/api/v1/assets", nil), ok, nil); status != 204 {
		t.Fatalf("user without the obligation blocked: %d", status)
	}
	if status, _ := serveWith(env.svc.Enforce2FASetup, httptest.NewRequest(http.MethodGet, "/api/v1/assets", nil), nil, nil); status != 204 {
		t.Fatalf("anonymous request blocked: %d", status)
	}
	if status, _ := serveWith(env.svc.Enforce2FASetup, httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil), must, nil); status != 204 {
		t.Fatalf("allow-listed route blocked: %d", status)
	}
}

func TestAllowedDuring2FASetup(t *testing.T) {
	cases := []struct {
		method, path string
		want         bool
	}{
		{"GET", "/api/v1/auth/me", true},
		{"PATCH", "/api/v1/auth/me", true},
		{"DELETE", "/api/v1/auth/me", false},
		{"POST", "/api/v1/auth/logout", true},
		{"POST", "/api/v1/auth/password", true},
		{"POST", "/api/v1/auth/2fa/setup", true},
		{"POST", "/api/v1/auth/2fa/enable", true},
		{"POST", "/api/v1/auth/2fa/disable", false},
		{"GET", "/api/v1/auth/sessions", true},
		{"DELETE", "/api/v1/auth/sessions/0b9c7a1e-8d7c-4b41-9a51-3f4b8f6f7a10", true},
		{"GET", "/api/v1/auth/sessions/x/y", false},
		{"GET", "/api/v1/auth/sessionsx", false},
		{"GET", "/api/v1/settings/public", true},
		{"PATCH", "/api/v1/settings/public", false},
		{"GET", "/api/v1/settings", false},
		{"GET", "/api/v1/permissions", true},
		{"GET", "/api/v1/users", false},
		{"POST", "/api/v1/tokens", false},
		{"POST", "/api/v1/realtime/ticket", false},
		{"GET", "/api/v1/auth/me/", false}, // non-canonical paths are denied
		{"GET", "/api/v1//auth/me", false},
		{"GET", "/api/v1/users/../auth/me", false},
		{"GET", "/api/v1/users%2F..%2Fauth%2Fme", false},
		{"DELETE", "/api/v1/auth/sessions/x%2F..%2F..%2Fusers", false},
		{"GET", "/api/v1/auth/sessions/../../users", false},
		{"GET", "/api/v1/auth/me/../../users", false},
		{"GET", "", false},
		{"GET", "/api/v1x/auth/me", false},
		{"GET", "/auth/me", false},
	}
	for _, c := range cases {
		if got := allowedDuring2FASetup(c.method, c.path); got != c.want {
			t.Errorf("allowedDuring2FASetup(%s %s) = %v, want %v", c.method, c.path, got, c.want)
		}
	}
}
