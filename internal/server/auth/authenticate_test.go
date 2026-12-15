package auth

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/identity"
	"github.com/infradash/infradash/internal/server/settings"
)

// capture runs Authenticate and returns the principal and session state seen
// by the next handler.
func capture(t *testing.T, svc *Service, req *http.Request) (*identity.Principal, *sessionState) {
	t.Helper()
	var p *identity.Principal
	var st *sessionState
	called := false
	h := svc.Authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		p = identity.FromContext(r.Context())
		st = sessionStateFrom(r.Context())
	}))
	h.ServeHTTP(httptest.NewRecorder(), req)
	if !called {
		t.Fatal("Authenticate must never reject a request")
	}
	return p, st
}

func sessionOwner() owner {
	return owner{UserID: "u-1", Username: "alice", DisplayName: "Alice", IsActive: true,
		RoleName: "operator", RolePermissions: []string{"assets:read", "assets:write", "overview:read"}}
}

func cookieRequest(token string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: token})
	return r
}

func bearerRequest(token string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	return r
}

func TestAuthenticateSession(t *testing.T) {
	env := newTestEnv(t)
	now := env.clock.Now()
	token := mustRandom(t, sessionTokenLen)
	env.creds.addSession(token, &sessionRecord{ID: "s-1", CSRFToken: "csrf-1",
		LastSeenAt: now.Add(-30 * time.Second), ExpiresAt: now.Add(time.Hour), Owner: sessionOwner()})

	p, st := capture(t, env.svc, cookieRequest(token))
	if p == nil || st == nil {
		t.Fatal("valid session not authenticated")
	}
	if p.UserID != "u-1" || p.SessionID != "s-1" || p.AuthMethod != identity.MethodSession ||
		p.MFAPending || p.MustSetup2FA || !reflect.DeepEqual(p.Permissions, sessionOwner().RolePermissions) {
		t.Fatalf("unexpected principal %+v", p)
	}
	if st.csrfToken != "csrf-1" || !st.expiresAt.Equal(now.Add(time.Hour)) {
		t.Fatalf("unexpected session state %+v", st)
	}
	if len(env.creds.sessionTouchs) != 0 {
		t.Fatal("last_seen_at updated although it is less than a minute old")
	}

	env.clock.Advance(time.Minute)
	if p, _ := capture(t, env.svc, cookieRequest(token)); p == nil {
		t.Fatal("session lost")
	}
	if len(env.creds.sessionTouchs) != 1 {
		t.Fatalf("expected one touch, got %d", len(env.creds.sessionTouchs))
	}
}

func TestAuthenticateSessionRejections(t *testing.T) {
	cases := map[string]func(rec *sessionRecord, now time.Time){
		"absolute expiry": func(rec *sessionRecord, now time.Time) { rec.ExpiresAt = now },
		"idle expiry":     func(rec *sessionRecord, now time.Time) { rec.LastSeenAt = now.Add(-721 * time.Minute) },
		"inactive user":   func(rec *sessionRecord, _ time.Time) { rec.Owner.IsActive = false },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			env := newTestEnv(t)
			now := env.clock.Now()
			token := mustRandom(t, sessionTokenLen)
			rec := &sessionRecord{ID: "s", CSRFToken: "c", LastSeenAt: now, ExpiresAt: now.Add(time.Hour), Owner: sessionOwner()}
			mutate(rec, now)
			env.creds.addSession(token, rec)
			if p, _ := capture(t, env.svc, cookieRequest(token)); p != nil {
				t.Fatalf("principal %+v must not be resolved", p)
			}
		})
	}
}

func TestAuthenticateMalformedCookieSkipsLookup(t *testing.T) {
	env := newTestEnv(t)
	for _, v := range []string{"", "short", mustRandom(t, sessionTokenLen) + "x", "!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!"} {
		if p, _ := capture(t, env.svc, cookieRequest(v)); p != nil {
			t.Fatalf("malformed cookie %q authenticated", v)
		}
	}
	if env.creds.lookups != 0 {
		t.Fatalf("malformed cookies must not reach the store (%d lookups)", env.creds.lookups)
	}
}

func TestAuthenticateStoreErrorFailsClosed(t *testing.T) {
	env := newTestEnv(t)
	env.creds.err = errors.New("database down")
	if p, _ := capture(t, env.svc, cookieRequest(mustRandom(t, sessionTokenLen))); p != nil {
		t.Fatal("store error must not authenticate")
	}
}

func TestAuthenticateMFAPendingAndMandatory2FA(t *testing.T) {
	env := newTestEnv(t)
	now := env.clock.Now()
	pending := mustRandom(t, sessionTokenLen)
	full := mustRandom(t, sessionTokenLen)
	o := sessionOwner()
	env.creds.addSession(pending, &sessionRecord{ID: "p", MFAPending: true, LastSeenAt: now, ExpiresAt: now.Add(time.Minute), Owner: o})
	env.creds.addSession(full, &sessionRecord{ID: "f", LastSeenAt: now, ExpiresAt: now.Add(time.Hour), Owner: o})

	p, _ := capture(t, env.svc, cookieRequest(pending))
	if p == nil || !p.MFAPending || p.MustSetup2FA || len(p.Permissions) != 0 {
		t.Fatalf("pending session: %+v", p)
	}
	if p, _ := capture(t, env.svc, cookieRequest(full)); p == nil || p.MustSetup2FA {
		t.Fatalf("2FA not mandatory yet: %+v", p)
	}
	env.settings.values[settings.Require2FA] = true
	if p, _ := capture(t, env.svc, cookieRequest(full)); p == nil || !p.MustSetup2FA {
		t.Fatalf("2FA mandatory, user without TOTP: %+v", p)
	}
	o.TOTPEnabled = true
	env.creds.addSession(full, &sessionRecord{ID: "f", LastSeenAt: now, ExpiresAt: now.Add(time.Hour), Owner: o})
	if p, _ := capture(t, env.svc, cookieRequest(full)); p == nil || p.MustSetup2FA {
		t.Fatalf("2FA mandatory, user with TOTP: %+v", p)
	}
}

func TestAuthenticateAPIToken(t *testing.T) {
	env := newTestEnv(t)
	now := env.clock.Now()
	o := sessionOwner()
	apiTok := "idt_" + mustRandom(t, apiTokenRandomLen)
	env.creds.addToken(apiTok, &tokenRecord{ID: "t-1", Kind: TokenKindAPI,
		Permissions: []string{"assets:read", "users:write"}, Owner: o})

	p, st := capture(t, env.svc, bearerRequest(apiTok))
	if p == nil || st != nil {
		t.Fatalf("api token: principal=%+v state=%+v", p, st)
	}
	// users:write is not granted by the owner's role anymore: intersected away.
	if p.AuthMethod != identity.MethodAPIToken || p.TokenID != "t-1" || p.TokenKind != TokenKindAPI ||
		!reflect.DeepEqual(p.Permissions, []string{"assets:read"}) || p.MustSetup2FA {
		t.Fatalf("unexpected principal %+v", p)
	}
	if len(env.creds.tokenTouches) != 1 {
		t.Fatal("first use must record last_used_at")
	}
	capture(t, env.svc, bearerRequest(apiTok))
	if len(env.creds.tokenTouches) != 1 {
		t.Fatal("last_used_at must be throttled")
	}

	kiosk := "idt_" + mustRandom(t, apiTokenRandomLen)
	env.creds.addToken(kiosk, &tokenRecord{ID: "t-2", Kind: TokenKindKiosk,
		Permissions: []string{"assets:read", "overview:read"}, Owner: o})
	if p, _ := capture(t, env.svc, bearerRequest(kiosk)); p == nil ||
		!reflect.DeepEqual(p.Permissions, []string{identity.PermOverviewRead}) {
		t.Fatalf("kiosk token: %+v", p)
	}

	past := now.Add(-time.Second)
	rejected := map[string]*tokenRecord{
		"revoked":        {ID: "r", Kind: TokenKindAPI, RevokedAt: &past, Owner: o},
		"expired":        {ID: "e", Kind: TokenKindAPI, ExpiresAt: &past, Owner: o},
		"inactive owner": {ID: "i", Kind: TokenKindAPI, Owner: owner{UserID: "u", IsActive: false}},
	}
	for name, rec := range rejected {
		tok := "idt_" + mustRandom(t, apiTokenRandomLen)
		env.creds.addToken(tok, rec)
		if p, _ := capture(t, env.svc, bearerRequest(tok)); p != nil {
			t.Errorf("%s token authenticated", name)
		}
	}
}

func TestAuthenticateBearerTakesPrecedence(t *testing.T) {
	env := newTestEnv(t)
	now := env.clock.Now()
	cookie := mustRandom(t, sessionTokenLen)
	env.creds.addSession(cookie, &sessionRecord{ID: "s", LastSeenAt: now, ExpiresAt: now.Add(time.Hour), Owner: sessionOwner()})

	for _, bad := range []string{"idt_" + mustRandom(t, apiTokenRandomLen), "garbage", ""} {
		r := cookieRequest(cookie)
		r.Header.Set("Authorization", "Bearer "+bad)
		if p, _ := capture(t, env.svc, r); p != nil {
			t.Fatalf("invalid bearer %q fell back to the cookie", bad)
		}
	}
	// Another scheme (e.g. Basic from a reverse proxy) does not shadow the cookie.
	r := cookieRequest(cookie)
	r.Header.Set("Authorization", "Basic dXNlcjpwYXNz")
	if p, _ := capture(t, env.svc, r); p == nil || p.AuthMethod != identity.MethodSession {
		t.Fatal("Basic auth header must not prevent cookie authentication")
	}
}

func TestBearerTokenParsing(t *testing.T) {
	cases := []struct {
		header, token string
		ok            bool
	}{
		{"Bearer abc", "abc", true},
		{"bearer abc", "abc", true},
		{"BEARER   abc  ", "abc", true},
		{"Bearer", "", true},
		{"Basic abc", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		if c.header != "" {
			r.Header.Set("Authorization", c.header)
		}
		tok, ok := bearerToken(r)
		if tok != c.token || ok != c.ok {
			t.Errorf("bearerToken(%q) = %q, %v", c.header, tok, ok)
		}
	}
}

func TestValidAPITokenFormat(t *testing.T) {
	good := "idt_" + mustRandom(t, apiTokenRandomLen)
	for tok, want := range map[string]bool{
		good:                    true,
		good[:len(good)-1]:      false,
		good + "a":              false,
		"ida_" + good[4:]:       false,
		"idt_" + "!" + good[5:]: false,
	} {
		if validAPITokenFormat(tok) != want {
			t.Errorf("validAPITokenFormat(%q) != %v", tok, want)
		}
	}
}

func TestSanitizeUserAgent(t *testing.T) {
	if got := sanitizeUserAgent("Mozilla/5.0\r\n\x00evil"); got != "Mozilla/5.0evil" {
		t.Fatalf("got %q", got)
	}
	long := ""
	for len(long) < 600 {
		long += "é"
	}
	if got := sanitizeUserAgent(long); len(got) > maxUserAgentLen {
		t.Fatalf("not truncated: %d", len(got))
	}
}
