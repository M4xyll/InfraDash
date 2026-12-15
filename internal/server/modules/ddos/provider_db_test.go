package ddos

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/integrationsapi"
)

func typeDef(t *testing.T, m *Module, typ string) integrationsapi.TypeDef {
	t.Helper()
	for _, d := range m.TypeDefs() {
		if d.Type == typ {
			return d
		}
	}
	t.Fatalf("type %s not provided", typ)
	return integrationsapi.TypeDef{}
}

func TestGenericHTTPRunner(t *testing.T) {
	e := newEnv(t)
	var (
		mu      sync.Mutex
		payload = `{"data":{"attacks":[
			{"id":"g1","ip":"203.0.113.7","status":"active","started_at":"2026-03-01T10:00:00Z","vector":"UDP","peak_bps":1000},
			{"id":"g2","ip":"203.0.113.8","status":"active","started_at":1772359200}
		]}}`
		sawAuth string
		status  = http.StatusOK
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		sawAuth = r.Header.Get("Authorization") + "|" + r.Header.Get("X-Api-Key") + "|" + r.Method
		w.WriteHeader(status)
		_, _ = w.Write([]byte(payload))
	}))
	defer srv.Close()

	id := e.integration(TypeGenericHTTP, "generic", true,
		map[string]any{"url": srv.URL + "/attacks?x=1", "method": "POST", "items_path": "data.attacks"},
		map[string]string{"headers": "Authorization: Bearer t0k3n\nX-Api-Key: k"})
	runner, err := typeDef(t, e.mod, TypeGenericHTTP).New(e.instance(id))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	msg, err := runner.Test(ctx)
	if err != nil || !msg.OK || msg.Details["items"] != 2 || msg.Details["active"] != 2 {
		t.Fatalf("test = %+v, %v", msg, err)
	}
	var n int
	e.scalar(&n, `SELECT count(*) FROM ddos_events`)
	if n != 0 {
		t.Fatal("Test stored events")
	}
	if sawAuth != "Bearer t0k3n|k|POST" {
		t.Fatalf("request headers = %q", sawAuth)
	}

	if msg, err = runner.Sync(ctx); err != nil || !msg.OK {
		t.Fatalf("sync = %+v, %v", msg, err)
	}
	if row := e.event(id, "g1"); row.Status != StatusActive || *row.PeakBps != 1000 || row.Vector != "UDP" {
		t.Fatalf("g1 = %+v", row)
	}
	if row := e.event(id, "g2"); !row.StartedAt.Equal(time.Unix(1772359200, 0)) {
		t.Fatalf("g2 = %+v", row)
	}
	e.bus.take(t, 2)

	// g2 disappears from the list: ended by reconciliation.
	mu.Lock()
	payload = `{"data":{"attacks":[{"id":"g1","ip":"203.0.113.7","status":"active"}]}}`
	mu.Unlock()
	if _, err := runner.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if e.event(id, "g2").Status != StatusEnded || e.event(id, "g1").Status != StatusActive {
		t.Fatal("reconciliation failed")
	}
	if got := e.bus.take(t, 1); len(got) != 1 || got[0] != "ddos.event_ended:g2" {
		t.Fatalf("events = %v", got)
	}

	// Provider errors fail the sync without touching the data; the message
	// never contains the URL (it may hold an API key).
	mu.Lock()
	status = http.StatusBadGateway
	mu.Unlock()
	_, err = runner.Sync(ctx)
	if err == nil || !strings.Contains(err.Error(), "HTTP 502") || strings.Contains(err.Error(), srv.URL) {
		t.Fatalf("sync error = %v", err)
	}
	if e.event(id, "g1").Status != StatusActive {
		t.Fatal("failed sync ended attacks")
	}
	mu.Lock()
	status, payload = http.StatusOK, "<html>"
	mu.Unlock()
	if msg, _ := runner.Test(ctx); msg.OK || !strings.Contains(msg.Message, "not valid JSON") {
		t.Fatalf("test on HTML = %+v", msg)
	}
}

func TestGenericHTTPRunnerConfigErrors(t *testing.T) {
	e := newEnv(t)
	def := typeDef(t, e.mod, TypeGenericHTTP)
	cases := []struct {
		config  map[string]any
		secrets map[string]string
		want    string
	}{
		{map[string]any{"url": "ftp://x"}, nil, "url"},
		{map[string]any{"url": "https://u:p@x.test/"}, nil, "credentials"},
		{map[string]any{"url": "https://x.test/", "method": "DELETE"}, nil, "method"},
		{map[string]any{"url": "https://x.test/"}, map[string]string{"headers": "Host: evil.test"}, "cannot be set"},
		{map[string]any{"url": "https://x.test/", "id_field": "", "started_field": ""}, nil, "id_field or started_field"},
		{map[string]any{"url": "https://x.test/", "items_path": "a..b"}, nil, "items_path"},
	}
	for i, c := range cases {
		id := e.integration(TypeGenericHTTP, "g"+strconv.Itoa(i), true, c.config, c.secrets)
		_, err := def.New(e.instance(id))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("case %d: err = %v, want %q", i, err, c.want)
		}
		if err != nil && strings.Contains(err.Error(), "evil") {
			t.Errorf("case %d: error leaks a secret header value: %v", i, err)
		}
	}
}

// fakeOVH emulates the subset of the OVH API used by the runner and checks
// every signature.
type fakeOVH struct {
	t          *testing.T
	srv        *httptest.Server
	mu         sync.Mutex
	auto       map[string][]string // block -> auto-mitigated IPs
	manual     map[string][]string
	entryState map[string]string // ip -> state
	clockSkew  int64
	badSigs    atomic.Int32
	statsCalls atomic.Int32
	calls      []string
}

const (
	ovhTestAppSecret   = "app-secret-123"
	ovhTestConsumerKey = "consumer-key-456"
)

func newFakeOVH(t *testing.T) *fakeOVH {
	f := &fakeOVH{t: t, auto: map[string][]string{}, manual: map[string][]string{}, entryState: map[string]string{}, clockSkew: 120}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeOVH) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	uri := r.RequestURI // escaped, as signed
	f.calls = append(f.calls, uri)
	path, query, _ := strings.Cut(strings.TrimPrefix(uri, "/1.0"), "?")
	if path == "/auth/time" {
		fmt.Fprint(w, time.Now().Unix()+f.clockSkew)
		return
	}
	ts, _ := strconv.ParseInt(r.Header.Get("X-Ovh-Timestamp"), 10, 64)
	want := ovhSignature(ovhTestAppSecret, ovhTestConsumerKey, r.Method, f.srv.URL+uri, "", ts)
	if r.Header.Get("X-Ovh-Application") != "app-key" || r.Header.Get("X-Ovh-Consumer") != ovhTestConsumerKey ||
		r.Header.Get("X-Ovh-Signature") != want || abs(time.Now().Unix()+f.clockSkew-ts) > 2 {
		f.badSigs.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"message":"Invalid signature"}`)
		return
	}
	switch {
	case path == "/ip":
		writeJSON(w, []string{"203.0.113.0/24", "10.0.0.0/8", "2001:db8::/56"})
	case strings.HasSuffix(path, "/stats"):
		f.statsCalls.Add(1)
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"message":"The requested object (stats) does not exist"}`)
	case strings.HasPrefix(path, "/ip/203.0.113.0%2F24/mitigation/"):
		ip := strings.TrimPrefix(path, "/ip/203.0.113.0%2F24/mitigation/")
		writeJSON(w, map[string]any{"ipOnMitigation": ip, "auto": true, "permanent": false, "state": f.entryState[ip]})
	case path == "/ip/203.0.113.0%2F24/mitigation":
		if query == "auto=true" {
			writeJSON(w, nonNilList(f.auto["203.0.113.0/24"]))
		} else {
			writeJSON(w, nonNilList(f.manual["203.0.113.0/24"]))
		}
	default:
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"message":"not found"}`)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func nonNilList(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func TestOVHRunner(t *testing.T) {
	e := newEnv(t)
	ovh := newFakeOVH(t)
	e.mod.ovhBaseURLs = map[string]string{"ovh-eu": ovh.srv.URL + "/1.0"}
	srv := e.server("edge")
	e.subnet("203.0.113.0/24", srv)
	ovh.auto["203.0.113.0/24"] = []string{"203.0.113.7"}
	ovh.manual["203.0.113.0/24"] = []string{"203.0.113.9"}
	ovh.entryState["203.0.113.7"] = "ok"

	id := e.integration(TypeOVH, "ovh", true, map[string]any{"endpoint": "ovh-eu", "application_key": "app-key"},
		map[string]string{"application_secret": ovhTestAppSecret, "consumer_key": ovhTestConsumerKey})
	def := typeDef(t, e.mod, TypeOVH)
	runner, err := def.New(e.instance(id))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	msg, err := runner.Test(ctx)
	if err != nil || !msg.OK || msg.Details["ip_blocks"] != 2 || msg.Details["clock_offset_seconds"] == int64(0) {
		t.Fatalf("test = %+v, %v", msg, err)
	}

	if msg, err = runner.Sync(ctx); err != nil || !msg.OK {
		t.Fatalf("sync = %+v, %v", msg, err)
	}
	if n := ovh.badSigs.Load(); n != 0 {
		t.Fatalf("%d requests had a bad signature", n)
	}
	var extID string
	e.scalar(&extID, `SELECT external_id FROM ddos_events WHERE integration_id = $1 AND status = 'active'`, id)
	if !strings.HasPrefix(extID, "ovh:203.0.113.7:") {
		t.Fatalf("external id = %s", extID)
	}
	if row := e.event(id, extID); row.AssetID == nil || *row.AssetID != srv {
		t.Fatalf("row = %+v", row)
	}
	want := map[string]string{
		"203.0.113.0/24": "auto/attacked/" + srv,
		"203.0.113.7":    "auto/attacked/" + srv,
		"203.0.113.9":    "permanent/calm/" + srv,
		"2001:db8::/56":  "auto/calm/",
	}
	if got := e.protectedRows(id); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("protected = %v, want %v", got, want)
	}
	if got := e.bus.take(t, 1); len(got) != 1 || got[0] != "ddos.event_started:"+extID {
		t.Fatalf("events = %v", got)
	}
	// Stats endpoint missing: tried once, then paused.
	if n := ovh.statsCalls.Load(); n != 1 {
		t.Fatalf("stats calls = %d", n)
	}

	// Second sync, still under attack: same event, no new one, no stats call.
	runner, _ = def.New(e.instance(id))
	if _, err := runner.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	var count int
	e.scalar(&count, `SELECT count(*) FROM ddos_events WHERE integration_id = $1`, id)
	if count != 1 || ovh.statsCalls.Load() != 1 {
		t.Fatalf("events = %d, stats calls = %d", count, ovh.statsCalls.Load())
	}

	// Mitigation being removed: the attack is over.
	ovh.mu.Lock()
	ovh.entryState["203.0.113.7"] = "removalPending"
	ovh.mu.Unlock()
	if _, err := runner.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if row := e.event(id, extID); row.Status != StatusEnded {
		t.Fatalf("row = %+v", row)
	}
	if got := e.bus.take(t, 1); len(got) != 1 || got[0] != "ddos.event_ended:"+extID {
		t.Fatalf("events = %v", got)
	}
	if got := e.protectedRows(id); got["203.0.113.0/24"] != "auto/calm/"+srv {
		t.Fatalf("protected = %v", got)
	}

	// A new attack on the same IP gets a new event.
	ovh.mu.Lock()
	ovh.entryState["203.0.113.7"] = "ok"
	ovh.mu.Unlock()
	e.mod.now = func() time.Time { return time.Now().Add(time.Minute) }
	if _, err := runner.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	e.scalar(&count, `SELECT count(*) FROM ddos_events WHERE integration_id = $1`, id)
	if count != 2 {
		t.Fatalf("events = %d", count)
	}
}

func TestOVHRunnerErrors(t *testing.T) {
	e := newEnv(t)
	ovh := newFakeOVH(t)
	e.mod.ovhBaseURLs = map[string]string{"ovh-eu": ovh.srv.URL + "/1.0"}
	def := typeDef(t, e.mod, TypeOVH)

	// Wrong secret: Test reports it, Sync fails without exposing secrets.
	id := e.integration(TypeOVH, "bad", true, map[string]any{"endpoint": "ovh-eu", "application_key": "app-key", "ip_blocks": []string{"203.0.113.0/24"}},
		map[string]string{"application_secret": "wrong-secret", "consumer_key": ovhTestConsumerKey})
	runner, err := def.New(e.instance(id))
	if err != nil {
		t.Fatal(err)
	}
	msg, err := runner.Test(context.Background())
	if err != nil || msg.OK || !strings.Contains(msg.Message, "Invalid signature") {
		t.Fatalf("test = %+v, %v", msg, err)
	}
	_, err = runner.Sync(context.Background())
	if err == nil || strings.Contains(err.Error(), "wrong-secret") || strings.Contains(err.Error(), ovhTestConsumerKey) {
		t.Fatalf("sync error = %v", err)
	}

	for i, c := range []struct {
		config map[string]any
		want   string
	}{
		{map[string]any{"endpoint": "ovh-xx", "application_key": "k"}, "endpoint"},
		{map[string]any{"endpoint": "ovh-eu"}, "required"},
		{map[string]any{"endpoint": "ovh-eu", "application_key": "k", "ip_blocks": "nope"}, "ip_blocks"},
	} {
		id := e.integration(TypeOVH, "cfg"+strconv.Itoa(i), true, c.config,
			map[string]string{"application_secret": "s", "consumer_key": "c"})
		if _, err := def.New(e.instance(id)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("case %d: err = %v, want %q", i, err, c.want)
		}
	}
}

func TestWebhookRunner(t *testing.T) {
	e := newEnv(t)
	def := typeDef(t, e.mod, TypeWebhook)
	if def.SupportsSync || !def.SupportsWebhook {
		t.Fatalf("flags = %v %v", def.SupportsSync, def.SupportsWebhook)
	}
	short := e.integration(TypeWebhook, "short", true, map[string]any{}, map[string]string{webhookSecretKey: "short"})
	r, _ := def.New(e.instance(short))
	if msg, _ := r.Test(context.Background()); msg.OK {
		t.Fatalf("short secret accepted: %+v", msg)
	}
	good := e.integration(TypeWebhook, "good", true, map[string]any{}, map[string]string{webhookSecretKey: testSigningSecret})
	r, _ = def.New(e.instance(good))
	if msg, _ := r.Test(context.Background()); !msg.OK {
		t.Fatalf("test = %+v", msg)
	}
	if _, err := r.Sync(context.Background()); err == nil {
		t.Fatal("webhook sync should fail")
	}
}

func TestTypeDefsAreWellFormed(t *testing.T) {
	e := newEnv(t)
	for _, d := range e.mod.TypeDefs() {
		if d.Category != integrationsapi.CategoryDDoS || d.New == nil || d.Name == "" || d.Description == "" {
			t.Errorf("%s: incomplete definition", d.Type)
		}
		for _, f := range d.Fields {
			if (f.Secret || f.Type == integrationsapi.FieldPassword) && f.Default != nil {
				t.Errorf("%s.%s: secret field with a default", d.Type, f.Key)
			}
		}
	}
	raw, err := json.Marshal(e.mod.TypeDefs())
	if err != nil || strings.Contains(string(raw), `"New"`) {
		t.Fatalf("type defs encode: %v %s", err, raw)
	}
}
