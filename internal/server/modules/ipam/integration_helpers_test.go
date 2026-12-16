package ipam_test

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/M4xyll/InfraDash/internal/server/auth"
	"github.com/M4xyll/InfraDash/internal/server/auth/authtest"
	"github.com/M4xyll/InfraDash/internal/server/modules/ipam"
)

type harness struct {
	t     *testing.T
	pool  *pgxpool.Pool
	svc   *auth.Service
	h     http.Handler
	admin *authtest.Client
	me    *auth.Me
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	pool := authtest.NewDB(t)
	deps := authtest.NewDeps(t, pool)
	svc, err := auth.New(deps)
	if err != nil {
		t.Fatal(err)
	}
	mod, err := ipam.New(deps)
	if err != nil {
		t.Fatal(err)
	}
	h := authtest.NewRouter(svc, mod)
	admin, me := authtest.Bootstrap(t, h, svc)
	return &harness{t: t, pool: pool, svc: svc, h: h, admin: admin, me: me}
}

const viewerPassword = "Viewer-Pass-2026!"

// viewer creates a user with the viewer role and returns a signed-in client.
func (h *harness) viewer() *authtest.Client {
	h.t.Helper()
	hash, err := h.svc.HashPassword(context.Background(), viewerPassword)
	if err != nil {
		h.t.Fatal(err)
	}
	h.exec(`INSERT INTO users (email, username, display_name, password_hash, role_id)
		VALUES ('viewer@example.test', 'viewer', 'Viewer', $1, $2)`, hash, authtest.RoleID(h.t, h.pool, "viewer"))
	c, _ := authtest.Login(h.t, h.h, "viewer", viewerPassword)
	return c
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

// server inserts a server asset directly (the inventory module is not under test).
func (h *harness) server(name string) string {
	h.t.Helper()
	var id string
	h.scalar(&id, `INSERT INTO assets (kind, name, status) VALUES ('server', $1, 'up') RETURNING id`, name)
	return id
}

func (h *harness) location(name string) string {
	h.t.Helper()
	var id string
	h.scalar(&id, `INSERT INTO locations (name) VALUES ($1) RETURNING id`, name)
	return id
}

func (h *harness) createSubnet(body map[string]any) ipam.Subnet {
	h.t.Helper()
	var s ipam.Subnet
	h.admin.Do(http.MethodPost, "/api/v1/ipam/subnets", body).Expect(h.t, http.StatusCreated).JSON(h.t, &s)
	return s
}

func (h *harness) getSubnet(id string) ipam.Subnet {
	h.t.Helper()
	var s ipam.Subnet
	h.admin.Do(http.MethodGet, "/api/v1/ipam/subnets/"+id, nil).Expect(h.t, http.StatusOK).JSON(h.t, &s)
	return s
}

func (h *harness) createAddress(body map[string]any) ipam.IPAddress {
	h.t.Helper()
	var a ipam.IPAddress
	h.admin.Do(http.MethodPost, "/api/v1/ipam/addresses", body).Expect(h.t, http.StatusCreated).JSON(h.t, &a)
	return a
}

func (h *harness) getAddress(id string) ipam.IPAddress {
	h.t.Helper()
	var a ipam.IPAddress
	h.admin.Do(http.MethodGet, "/api/v1/ipam/addresses/"+id, nil).Expect(h.t, http.StatusOK).JSON(h.t, &a)
	return a
}

// subnetOf returns the subnet id linked to the address row ("" when none).
func (h *harness) subnetOf(address string) string {
	h.t.Helper()
	var id *string
	h.scalar(&id, `SELECT subnet_id::text FROM ip_addresses WHERE address = $1::inet`, address)
	if id == nil {
		return ""
	}
	return *id
}

// assertExactKeys checks that raw is a JSON object with exactly keys.
func assertExactKeys(t *testing.T, what string, raw json.RawMessage, keys ...string) {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	got := make([]string, 0, len(m))
	for k := range m {
		got = append(got, k)
	}
	sort.Strings(got)
	want := append([]string(nil), keys...)
	sort.Strings(want)
	if len(got) != len(want) {
		t.Fatalf("%s keys = %v, want %v", what, got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("%s keys = %v, want %v", what, got, want)
		}
	}
}

// field returns the raw JSON value of key in the object raw.
func field(t *testing.T, raw json.RawMessage, key string) string {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return string(m[key])
}

var subnetKeys = []string{"id", "cidr", "version", "name", "description", "location", "routed_to", "vlan_id",
	"gateway", "dns_servers", "is_public", "tags", "parent_subnet_id", "ranges", "usage", "created_at", "updated_at"}

var usageKeys = []string{"size", "assigned", "reserved", "dhcp", "deprecated", "free", "utilization_pct"}

var addressKeys = []string{"id", "address", "version", "status", "subnet", "asset", "interface_name", "is_primary",
	"dns_name", "mac", "description", "reserved_until", "source", "created_at", "updated_at"}
