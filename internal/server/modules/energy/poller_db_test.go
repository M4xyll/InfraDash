package energy

import (
	"context"
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/M4xyll/InfraDash/internal/server/events"
	"github.com/M4xyll/InfraDash/pkg/proxmox"
)

func TestPollerIntegratesReadings(t *testing.T) {
	e := newEnv(t)
	loc := e.location("Lab")
	srv := e.asset("server", "srv", &loc, nil)
	e.call(http.MethodPut, "/api/v1/energy/servers/"+srv,
		map[string]any{"type": "manual", "config": map[string]any{"watts": 120}, "poll_interval_seconds": 10}, http.StatusOK)
	sub := e.deps.Bus.Subscribe("test", 16, events.EnergyReading)
	defer sub.Close()

	ctx := context.Background()
	p := e.mod.poller
	// Readings at 10:59:55 and 11:00:05: 10 s split over two hours.
	e.now = at("2026-04-16T10:59:55Z")
	if err := p.load(ctx, e.now); err != nil {
		t.Fatal(err)
	}
	p.poll(ctx, p.sources[srv], nil)
	e.now = e.now.Add(10 * time.Second)
	p.poll(ctx, p.sources[srv], nil)

	var samples int
	e.scalar(&samples, `SELECT count(*) FROM energy_samples WHERE asset_id = $1`, srv)
	if samples != 2 {
		t.Fatalf("%d samples", samples)
	}
	rows, err := e.pool.Query(ctx, `SELECT hour, wh, covered_seconds, location_id::text FROM energy_hourly WHERE asset_id = $1 ORDER BY hour`, srv)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var h time.Time
		var wh float64
		var covered int
		var l string
		if err := rows.Scan(&h, &wh, &covered, &l); err != nil {
			t.Fatal(err)
		}
		if l != loc {
			t.Errorf("location %s", l)
		}
		near(t, "wh", wh, 120*5.0/3600)
		got = append(got, h.UTC().Format("15:04")+"/"+time.Duration(covered*int(time.Second)).String())
	}
	if strings.Join(got, ",") != "10:00/5s,11:00/5s" {
		t.Fatalf("hours %v", got)
	}

	var status string
	var watts float64
	e.scalar(&status, `SELECT status FROM energy_sources WHERE asset_id = $1`, srv)
	e.scalar(&watts, `SELECT last_watts FROM energy_sources WHERE asset_id = $1`, srv)
	if status != statusOK || watts != 120 {
		t.Fatalf("status %s, %v W", status, watts)
	}
	for range 2 {
		select {
		case ev := <-sub.C:
			if d := ev.Data.(events.EnergyReadingData); d.AssetID != srv || d.Watts != 120 {
				t.Fatalf("event %+v", d)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("no energy.reading event")
		}
	}

	// After a restart (fresh poller), integration resumes from the stored
	// sample; after a long outage it does not bridge the gap.
	e.mod.poller = newPoller(e.mod)
	p = e.mod.poller
	if err := p.load(ctx, e.now); err != nil {
		t.Fatal(err)
	}
	e.now = e.now.Add(10 * time.Second)
	p.poll(ctx, p.sources[srv], nil)
	var covered int
	e.scalar(&covered, `SELECT covered_seconds FROM energy_hourly WHERE asset_id = $1 AND hour = '2026-04-16T11:00:00Z'`, srv)
	if covered != 15 {
		t.Fatalf("covered %d after restart, want 15", covered)
	}
	e.now = e.now.Add(10 * time.Minute)
	p.poll(ctx, p.sources[srv], nil)
	e.scalar(&covered, `SELECT covered_seconds FROM energy_hourly WHERE asset_id = $1 AND hour = '2026-04-16T11:00:00Z'`, srv)
	if covered != 15 {
		t.Fatalf("a 10-minute gap was bridged (covered %d)", covered)
	}
}

func TestPollerRecordsErrors(t *testing.T) {
	e := newEnv(t)
	srv := e.asset("server", "srv", nil, nil)
	// Nothing listens on this port: the BMC read fails.
	e.call(http.MethodPut, "/api/v1/energy/servers/"+srv, map[string]any{
		"type": "ipmi", "config": map[string]any{"host": "127.0.0.1", "port": 9, "username": "ADMIN"},
		"secrets": map[string]any{"password": "hunter2"},
	}, http.StatusOK)
	ctx := context.Background()
	p := e.mod.poller
	if err := p.load(ctx, e.now); err != nil {
		t.Fatal(err)
	}
	p.poll(ctx, p.sources[srv], nil)
	s := decode[Source](t, e.call(http.MethodGet, "/api/v1/energy/servers/"+srv, nil, http.StatusOK))
	if s.Status != statusError || s.LastError == "" || strings.Contains(s.LastError, "hunter2") {
		t.Fatalf("source %+v", s)
	}
}

// fakeRedfish serves a minimal Redfish tree over TLS (self-signed).
func fakeRedfish(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); !ok || u != "root" || p != "calvin" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body := map[string]string{
			"/redfish/v1/Chassis":         `{"Members":[{"@odata.id":"/redfish/v1/Chassis/1"}]}`,
			"/redfish/v1/Chassis/1":       `{"Power":{"@odata.id":"/redfish/v1/Chassis/1/Power"}}`,
			"/redfish/v1/Chassis/1/Power": `{"PowerControl":[{"PowerConsumedWatts":231}]}`,
		}[r.URL.Path]
		if body == "" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestRedfishSourceWithPinnedCertificate(t *testing.T) {
	e := newEnv(t)
	bmc := fakeRedfish(t)
	sum := sha256.Sum256(bmc.Certificate().Raw)
	fp := proxmox.FormatFingerprint(sum[:])
	srv := e.asset("server", "srv", nil, nil)
	path := "/api/v1/energy/servers/" + srv
	put := func(cfg map[string]any) {
		t.Helper()
		e.call(http.MethodPut, path, map[string]any{
			"type": "redfish", "config": cfg, "secrets": map[string]any{"password": "calvin"},
		}, http.StatusOK)
	}

	put(map[string]any{"url": bmc.URL, "username": "root", "verify_tls": false, "tls_fingerprint_sha256": fp})
	res := decode[TestResult](t, e.call(http.MethodPost, path+"/test", nil, http.StatusOK))
	if !res.OK || res.Watts == nil || *res.Watts != 231 {
		t.Fatalf("pinned test %+v", res)
	}

	// The self-signed certificate is refused without the pin, and the
	// message gives the fingerprint to pin.
	put(map[string]any{"url": bmc.URL, "username": "root"})
	res = decode[TestResult](t, e.call(http.MethodPost, path+"/test", nil, http.StatusOK))
	if res.OK || !strings.Contains(res.Message, fp) {
		t.Fatalf("unpinned test %+v", res)
	}

	wrong := strings.Repeat("AB:", 31) + "AB"
	put(map[string]any{"url": bmc.URL, "username": "root", "verify_tls": false, "tls_fingerprint_sha256": wrong})
	res = decode[TestResult](t, e.call(http.MethodPost, path+"/test", nil, http.StatusOK))
	if res.OK || !strings.Contains(res.Message, "fingerprint mismatch") {
		t.Fatalf("wrong pin test %+v", res)
	}
	if n := countAudit(t, e.pool, "energy.source.test"); n != 1 {
		t.Errorf("successful tests audited %d times", n)
	}
}
