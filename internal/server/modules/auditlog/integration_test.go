package auditlog

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/settings"
)

func TestAuditListAndPurge(t *testing.T) {
	pool := authtest.NewDB(t)
	deps := authtest.NewDeps(t, pool)
	svc, err := auth.New(deps)
	if err != nil {
		t.Fatal(err)
	}
	mod, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	h := authtest.NewRouter(svc, mod)
	admin, me := authtest.Bootstrap(t, h, svc) // writes auth.setup
	ctx := context.Background()

	deps.Audit.Log(ctx, audit.Entry{Action: "asset.create", TargetType: "asset", TargetID: "a1",
		Actor: &audit.Actor{Type: "user", ID: me.User.ID, Label: "admin"}, Metadata: map[string]any{"name": "srv1"}})
	deps.Audit.Log(ctx, audit.Entry{Action: "auth.login", Failed: true, Actor: &audit.Actor{Type: "anonymous"}})
	deps.Audit.Log(ctx, audit.Entry{Action: "agent.enroll", Actor: &audit.Actor{Type: "agent", ID: "ag1"}})
	if _, err := pool.Exec(ctx, `
		INSERT INTO audit_logs (occurred_at, actor_type, action, ip) VALUES
		 (now() - interval '400 days', 'system', 'old.entry', '10.0.0.1'),
		 (now() - interval '400 days', 'system', 'old.entry', NULL)`); err != nil {
		t.Fatal(err)
	}

	res := admin.Do(http.MethodGet, "/api/v1/audit?limit=2", nil).Expect(t, 200)
	var page httpx.List[Entry]
	res.JSON(t, &page)
	if page.Total != 6 || len(page.Items) != 2 || page.Items[0].Action != "agent.enroll" || page.Limit != 2 {
		t.Fatalf("first page %+v", page)
	}
	var raw struct {
		Items []map[string]json.RawMessage `json:"items"`
	}
	res.JSON(t, &raw)
	if len(raw.Items[0]) != 11 || string(raw.Items[0]["ip"]) != `"`+authtest.DefaultClientIP+`"` && string(raw.Items[0]["ip"]) != "null" {
		t.Fatalf("entry shape %v", raw.Items[0])
	}

	cases := map[string]int{
		"actor_type=anonymous":                     1,
		"success=false":                            1,
		"action=auth.*":                            2, // auth.setup + auth.login
		"action=asset.create&target_id=a1":         1,
		"target_type=asset&actor_id=" + me.User.ID: 1,
		"to=" + time.Now().Add(-24*time.Hour).UTC().Format(time.RFC3339): 2,
		"from=" + time.Now().Add(-time.Hour).UTC().Format(time.RFC3339):  4,
	}
	for q, want := range cases {
		var p httpx.List[Entry]
		admin.Do(http.MethodGet, "/api/v1/audit?"+q, nil).Expect(t, 200).JSON(t, &p)
		if p.Total != want || len(p.Items) != want {
			t.Errorf("%s: total=%d items=%d, want %d", q, p.Total, len(p.Items), want)
		}
	}
	var meta map[string]any
	var p httpx.List[Entry]
	admin.Do(http.MethodGet, "/api/v1/audit?action=asset.create", nil).Expect(t, 200).JSON(t, &p)
	if err := json.Unmarshal(p.Items[0].Metadata, &meta); err != nil || meta["name"] != "srv1" {
		t.Fatalf("metadata %s", p.Items[0].Metadata)
	}
	admin.Do(http.MethodGet, "/api/v1/audit?actor_type=root", nil).Expect(t, 422)

	// Permission: viewers do not hold audit:read; anonymous callers are rejected.
	if _, err := pool.Exec(ctx, `INSERT INTO users (email, username, password_hash, role_id)
		SELECT 'v@example.test', 'viewer1', password_hash, (SELECT id FROM roles WHERE name = 'viewer') FROM users LIMIT 1`); err != nil {
		t.Fatal(err)
	}
	vc, _ := authtest.Login(t, h, "viewer1", authtest.AdminPassword)
	vc.Do(http.MethodGet, "/api/v1/audit", nil).Expect(t, 403)
	authtest.NewClient(t, h).Do(http.MethodGet, "/api/v1/audit", nil).Expect(t, 401)

	// Purge: entries older than the retention (365 days by default) go away.
	if deps.Settings.Int(settings.AuditRetentionDays) != 365 {
		t.Fatal("unexpected default retention")
	}
	n, err := mod.purge(ctx)
	if err != nil || n != 2 {
		t.Fatalf("purge deleted %d (%v), want 2", n, err)
	}
	var old, purgeEntries int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action = 'old.entry'`).Scan(&old)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action = 'audit.purge' AND actor_type = 'system'`).Scan(&purgeEntries)
	if old != 0 || purgeEntries != 1 {
		t.Fatalf("old=%d purge entries=%d", old, purgeEntries)
	}
	if n, err := mod.purge(ctx); err != nil || n != 0 {
		t.Fatalf("second purge deleted %d (%v)", n, err)
	}
}

func TestPurgeInBatches(t *testing.T) {
	pool := authtest.NewDB(t)
	deps := authtest.NewDeps(t, pool)
	mod, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `
		INSERT INTO audit_logs (occurred_at, actor_type, action)
		SELECT now() - interval '4000 days', 'system', 'bulk' FROM generate_series(1, $1)`, purgeBatchSize+7); err != nil {
		t.Fatal(err)
	}
	n, err := mod.purge(ctx)
	if err != nil || n != purgeBatchSize+7 {
		t.Fatalf("purged %d (%v)", n, err)
	}
}
