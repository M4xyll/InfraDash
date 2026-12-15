package telemetry

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/discovery"
	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/pkg/protocol"
)

// fakeReconciler records the discovery calls made by report ingestion (the
// real discovery package is tested by its owners).
type fakeReconciler struct {
	mu          sync.Mutex
	inventories []string // asset ids
	guestCalls  int
	guests      []protocol.GuestReport
	invErr      error
}

func (f *fakeReconciler) ApplyInventory(_ context.Context, assetID string, _ *protocol.Inventory, opts discovery.ApplyOptions) (*discovery.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if opts.Reporter != discovery.SourceAgent {
		return nil, context.Canceled
	}
	f.inventories = append(f.inventories, assetID)
	return &discovery.Result{}, f.invErr
}

func (f *fakeReconciler) ApplyGuestReports(_ context.Context, _ string, reports []protocol.GuestReport, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.guestCalls++
	f.guests = append(f.guests, reports...)
	return nil
}

type harness struct {
	t     *testing.T
	pool  *pgxpool.Pool
	svc   *auth.Service
	mod   *Module
	disc  *fakeReconciler
	h     http.Handler
	admin *authtest.Client
	me    *auth.Me
	// seedAt is the time metric seeds end at (see seedSamples).
	seedAt time.Time
}

const testPublicURL = "https://dash.example.test"

func newHarness(t *testing.T) *harness {
	t.Helper()
	pool := authtest.NewDB(t)
	deps := authtest.NewDeps(t, pool)
	deps.Config.PublicURL = testPublicURL
	deps.Config.DistDir = t.TempDir()
	svc, err := auth.New(deps)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(deps); err != nil { // the production constructor validates
		t.Fatal(err)
	}
	disc := &fakeReconciler{}
	mod := newModule(deps, disc)

	api := authtest.NewRouter(svc, mod)
	root := chi.NewRouter()
	root.Use(testClientIP)
	mod.RegisterRootRoutes(root)
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/") {
			api.ServeHTTP(w, r)
			return
		}
		root.ServeHTTP(w, r)
	})
	admin, me := authtest.Bootstrap(t, h, svc)
	return &harness{t: t, pool: pool, svc: svc, mod: mod, disc: disc, h: h, admin: admin, me: me}
}

// testClientIP mirrors authtest's client IP override for the root routes.
func testClientIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := r.Header.Get(authtest.ClientIPHeader)
		if raw == "" {
			raw = authtest.DefaultClientIP
		}
		if ip, err := netip.ParseAddr(raw); err == nil {
			r = r.WithContext(httpx.WithClientIP(r.Context(), ip))
		}
		next.ServeHTTP(w, r)
	})
}

// agentCall sends a gzip-compressed JSON request like the agent does.
type agentCall struct {
	path   string
	body   any
	bearer string
	ip     string
	raw    []byte // sent as-is when set, with Content-Encoding: encoding
	enc    string
	plain  bool // body sent without gzip
}

func (h *harness) agent(c agentCall) *authtest.Response {
	h.t.Helper()
	data := c.raw
	if data == nil {
		var err error
		if data, err = json.Marshal(c.body); err != nil {
			h.t.Fatal(err)
		}
	}
	enc := c.enc
	if !c.plain && c.raw == nil {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		_, _ = zw.Write(data)
		_ = zw.Close()
		data, enc = buf.Bytes(), "gzip"
	}
	req := httptest.NewRequest(http.MethodPost, c.path, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	if enc != "" {
		req.Header.Set("Content-Encoding", enc)
	}
	if c.bearer != "" {
		req.Header.Set("Authorization", "Bearer "+c.bearer)
	}
	if c.ip != "" {
		req.Header.Set(authtest.ClientIPHeader, c.ip)
	}
	rec := httptest.NewRecorder()
	h.h.ServeHTTP(rec, req)
	return &authtest.Response{Status: rec.Code, Header: rec.Header(), Body: rec.Body.Bytes()}
}

// createToken creates an enrollment token through the API.
func (h *harness) createToken(body map[string]any) CreatedEnrollmentToken {
	h.t.Helper()
	var out CreatedEnrollmentToken
	h.admin.Do(http.MethodPost, "/api/v1/agents/enrollment-tokens", body).Expect(h.t, http.StatusCreated).JSON(h.t, &out)
	return out
}

func enrollRequest(token, hostname string, macs ...string) protocol.EnrollRequest {
	if macs == nil {
		macs = []string{}
	}
	return protocol.EnrollRequest{
		Token: token, AgentVersion: "1.0.0", ProtocolVersion: protocol.Version,
		Host: protocol.HostInfo{Hostname: hostname, OS: "linux", Arch: "amd64", Platform: "debian",
			PlatformVersion: "12", CPUModel: "EPYC", CPUThreads: 8, MemoryTotal: 16 << 30, MachineID: "m-" + hostname},
		MACAddresses: macs, IPAddresses: []string{}, Capabilities: []string{"docker"},
	}
}

// enroll enrolls an agent and returns the response.
func (h *harness) enroll(req protocol.EnrollRequest, ip string) protocol.EnrollResponse {
	h.t.Helper()
	var out protocol.EnrollResponse
	h.agent(agentCall{path: protocol.PathEnroll, body: req, ip: ip}).Expect(h.t, http.StatusCreated).JSON(h.t, &out)
	return out
}

func sampleReport() protocol.Report {
	return protocol.Report{
		ProtocolVersion: protocol.Version, AgentVersion: "1.0.1", Timestamp: time.Now().UTC(),
		Metrics: protocol.HostMetrics{
			CPUPercent: 12.5, Load1: 0.5, MemoryUsed: 4 << 30, MemoryTotal: 16 << 30, DiskUsed: 10 << 30,
			DiskTotal: 100 << 30, NetRxBps: 1_000_000, NetTxBps: 250_000, UptimeSeconds: 3600,
			Interfaces: []protocol.InterfaceMetrics{{Name: "eth0", RxBps: 1_000_000, TxBps: 250_000, IsUplink: true}},
		},
		Capabilities: []string{"docker", "zfs"},
	}
}

func (h *harness) exec(sql string, args ...any) {
	h.t.Helper()
	if _, err := h.pool.Exec(context.Background(), sql, args...); err != nil {
		h.t.Fatalf("exec %q: %v", sql, err)
	}
}

func (h *harness) scalar(dst any, sql string, args ...any) {
	h.t.Helper()
	if err := h.pool.QueryRow(context.Background(), sql, args...).Scan(dst); err != nil {
		h.t.Fatalf("query %q: %v", sql, err)
	}
}

// insertAsset creates an asset directly (inventory is another module).
func (h *harness) insertAsset(kind, name, source string, parentID *string) string {
	h.t.Helper()
	var id string
	h.scalar(&id, `INSERT INTO assets (kind, name, source, parent_id) VALUES ($1, $2, $3, $4) RETURNING id`,
		kind, name, source, parentID)
	return id
}

// subscribe captures bus events of the given types.
func (h *harness) subscribe(types ...string) *events.Subscription {
	h.t.Helper()
	s := h.mod.bus.Subscribe("test", 256, types...)
	h.t.Cleanup(s.Close)
	return s
}

// drain returns the events received so far.
func drain(s *events.Subscription) []events.Event {
	var out []events.Event
	for {
		select {
		case e := <-s.C:
			out = append(out, e)
		default:
			return out
		}
	}
}

func keysOf(t *testing.T, raw json.RawMessage) map[string]bool {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for k := range m {
		out[k] = true
	}
	return out
}

func assertExactKeys(t *testing.T, what string, raw json.RawMessage, keys ...string) {
	t.Helper()
	got := keysOf(t, raw)
	if len(got) != len(keys) {
		t.Fatalf("%s keys %v, want %v", what, got, keys)
	}
	for _, k := range keys {
		if !got[k] {
			t.Fatalf("%s is missing %q (has %v)", what, k, got)
		}
	}
}

// readOnly returns a bearer client holding the viewer role's read
// permissions on this module (no agents:write).
func (h *harness) readOnly() *authtest.Client {
	h.t.Helper()
	secret := authtest.InsertAPIToken(h.t, h.pool, h.me.User.ID, "api", []string{"agents:read", "metrics:read"})
	return &authtest.Client{T: h.t, Handler: h.h, Bearer: secret}
}

// viewer returns a signed-in session of a user holding the viewer role.
func (h *harness) viewer() *authtest.Client {
	h.t.Helper()
	const pw = "Viewer-Pass-2026!"
	hash, err := h.svc.HashPassword(context.Background(), pw)
	if err != nil {
		h.t.Fatal(err)
	}
	h.exec(`INSERT INTO users (email, username, display_name, password_hash, role_id)
		VALUES ('viewer@example.test', 'viewer', 'Viewer', $1, $2)`, hash, authtest.RoleID(h.t, h.pool, "viewer"))
	c, _ := authtest.Login(h.t, h.h, "viewer", pw)
	return c
}
