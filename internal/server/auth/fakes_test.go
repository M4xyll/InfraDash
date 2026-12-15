package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/config"
	"github.com/infradash/infradash/internal/server/secrets"
	"github.com/infradash/infradash/internal/server/settings"
)

// testArgonParams keep unit tests fast; production parameters are covered by
// a dedicated test.
var testArgonParams = argonParams{Memory: 64, Time: 1, Threads: 1, SaltLen: 16, KeyLen: 32}

// fakeCreds is an in-memory credentialStore.
type fakeCreds struct {
	mu            sync.Mutex
	sessions      map[string]*sessionRecord // hex(token hash) → record
	tokens        map[string]*tokenRecord
	err           error
	lookups       int
	sessionTouchs []string
	tokenTouches  []string
}

func newFakeCreds() *fakeCreds {
	return &fakeCreds{sessions: map[string]*sessionRecord{}, tokens: map[string]*tokenRecord{}}
}

func (f *fakeCreds) addSession(token string, rec *sessionRecord) {
	f.sessions[hex.EncodeToString(secrets.HashToken(token))] = rec
}

func (f *fakeCreds) addToken(token string, rec *tokenRecord) {
	f.tokens[hex.EncodeToString(secrets.HashToken(token))] = rec
}

func (f *fakeCreds) lookupSession(_ context.Context, h []byte) (*sessionRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lookups++
	if f.err != nil {
		return nil, f.err
	}
	rec, ok := f.sessions[hex.EncodeToString(h)]
	if !ok {
		return nil, errNotFound
	}
	cp := *rec
	return &cp, nil
}

func (f *fakeCreds) touchSession(_ context.Context, id string, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sessionTouchs = append(f.sessionTouchs, id)
	for _, rec := range f.sessions {
		if rec.ID == id {
			rec.LastSeenAt = at
		}
	}
	return nil
}

func (f *fakeCreds) lookupAPIToken(_ context.Context, h []byte) (*tokenRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lookups++
	if f.err != nil {
		return nil, f.err
	}
	rec, ok := f.tokens[hex.EncodeToString(h)]
	if !ok {
		return nil, errNotFound
	}
	cp := *rec
	return &cp, nil
}

func (f *fakeCreds) touchAPIToken(_ context.Context, id, _ string, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokenTouches = append(f.tokenTouches, id)
	for _, rec := range f.tokens {
		if rec.ID == id {
			t := at
			rec.LastUsedAt = &t
		}
	}
	return nil
}

// fakeSettings is an in-memory settingsStore.
type fakeSettings struct {
	mu     sync.Mutex
	values map[string]any
}

func newFakeSettings() *fakeSettings {
	return &fakeSettings{values: map[string]any{
		settings.SessionIdleMinutes: int64(720),
		settings.SessionMaxHours:    int64(168),
		settings.Require2FA:         false,
		settings.InstanceName:       "InfraDash",
	}}
}

func (f *fakeSettings) Int(k string) int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, _ := f.values[k].(int64)
	return v
}

func (f *fakeSettings) Bool(k string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, _ := f.values[k].(bool)
	return v
}

func (f *fakeSettings) String(k string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, _ := f.values[k].(string)
	return v
}

func (f *fakeSettings) Set(_ context.Context, k string, v any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.values[k] = v
	return nil
}

// fakeAudit records entries.
type fakeAudit struct {
	mu      sync.Mutex
	entries []audit.Entry
}

func (f *fakeAudit) Log(_ context.Context, e audit.Entry) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.entries = append(f.entries, e)
}

// testClock is a settable clock.
type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// testEnv bundles a Service built from fakes.
type testEnv struct {
	svc      *Service
	creds    *fakeCreds
	settings *fakeSettings
	audit    *fakeAudit
	clock    *testClock
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	box, err := secrets.NewBox(key)
	if err != nil {
		t.Fatal(err)
	}
	env := &testEnv{
		creds:    newFakeCreds(),
		settings: newFakeSettings(),
		audit:    &fakeAudit{},
		clock:    &testClock{t: time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)},
	}
	env.svc = newService(serviceDeps{
		cfg:       &config.Config{InsecureCookies: true, Version: "test"},
		creds:     env.creds,
		settings:  env.settings,
		audit:     env.audit,
		box:       box,
		passwords: newPasswordHasher(testArgonParams, 2),
		now:       env.clock.Now,
	})
	return env
}

// mustRandom returns a base62 string of n characters.
func mustRandom(t *testing.T, n int) string {
	t.Helper()
	s, err := secrets.RandomString(n)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
