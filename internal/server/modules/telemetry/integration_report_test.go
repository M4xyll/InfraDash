package telemetry

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/pkg/protocol"
)

// enrolledAgent enrolls a fresh server agent.
func (h *harness) enrolledAgent(host string) protocol.EnrollResponse {
	h.t.Helper()
	tok := h.createToken(map[string]any{})
	return h.enroll(enrollRequest(tok.Secret, host), "")
}

func (h *harness) report(secret string, rep protocol.Report) protocol.ReportResponse {
	h.t.Helper()
	var out protocol.ReportResponse
	h.agent(agentCall{path: protocol.PathReport, body: rep, bearer: secret, ip: "192.0.2.50"}).
		Expect(h.t, http.StatusOK).JSON(h.t, &out)
	return out
}

func TestReportIngestion(t *testing.T) {
	h := newHarness(t)
	ag := h.enrolledAgent("web-01")
	sub := h.subscribe(events.MetricsLive, events.AgentConnectionChanged)
	// Interface rows come from the inventory (discovery, faked here); live
	// metrics of interfaces without a row are not stored.
	h.exec(`INSERT INTO asset_interfaces (asset_id, name, is_uplink) VALUES ($1, 'eth0', true)`, ag.AssetID)

	res := h.agent(agentCall{path: protocol.PathReport, body: sampleReport(), bearer: ag.AgentToken, ip: "192.0.2.50"}).
		Expect(t, http.StatusOK)
	var raw json.RawMessage
	res.JSON(t, &raw)
	assertExactKeys(t, "ReportResponse", raw, "config", "server_time", "request_inventory")
	var out protocol.ReportResponse
	res.JSON(t, &out)
	if !out.RequestInventory || out.Config.ReportIntervalSeconds != 10 || out.Config.InventoryIntervalSeconds != 300 ||
		!out.Config.CollectDocker || !out.Config.CollectProxmox || out.ServerTime.IsZero() {
		t.Fatalf("response %+v", out)
	}

	var lastIP, version, caps string
	var seen bool
	h.scalar(&lastIP, `SELECT host(last_ip) FROM agents WHERE id = $1`, ag.AgentID)
	h.scalar(&version, `SELECT version FROM agents WHERE id = $1`, ag.AgentID)
	h.scalar(&caps, `SELECT array_to_string(capabilities, ',') FROM agents WHERE id = $1`, ag.AgentID)
	h.scalar(&seen, `SELECT last_seen_at > now() - interval '1 minute' FROM agents WHERE id = $1`, ag.AgentID)
	if lastIP != "192.0.2.50" || version != "1.0.1" || caps != "docker,zfs" || !seen {
		t.Fatalf("agent row ip=%s version=%s caps=%s seen=%v", lastIP, version, caps, seen)
	}
	var cpu float64
	var memUsed, rx int64
	var frac bool
	h.scalar(&cpu, `SELECT cpu_pct FROM metric_samples WHERE asset_id = $1`, ag.AssetID)
	h.scalar(&memUsed, `SELECT mem_used FROM metric_samples WHERE asset_id = $1`, ag.AssetID)
	h.scalar(&rx, `SELECT net_rx_bps FROM metric_samples WHERE asset_id = $1`, ag.AssetID)
	h.scalar(&frac, `SELECT ts = date_trunc('second', ts) FROM metric_samples WHERE asset_id = $1`, ag.AssetID)
	if cpu != 12.5 || memUsed != 4<<30 || rx != 1_000_000 || !frac {
		t.Fatalf("sample cpu=%v mem=%d rx=%d truncated=%v", cpu, memUsed, rx, frac)
	}
	var ifRx int64
	var uplink bool
	h.scalar(&ifRx, `SELECT rx_bps FROM asset_interfaces WHERE asset_id = $1 AND name = 'eth0'`, ag.AssetID)
	h.scalar(&uplink, `SELECT is_uplink FROM asset_interfaces WHERE asset_id = $1 AND name = 'eth0'`, ag.AssetID)
	if ifRx != 1_000_000 || !uplink {
		t.Fatalf("interface rx=%d uplink=%v", ifRx, uplink)
	}
	live, ok := h.mod.live.Get(ag.AssetID)
	if !ok || *live.CPUPct != 12.5 || *live.NetTxBps != 250_000 || *live.MemTotal != 16<<30 {
		t.Fatalf("live cache %+v %v", live, ok)
	}
	evs := drain(sub)
	if len(evs) != 2 || evs[0].Type != events.AgentConnectionChanged || evs[1].Type != events.MetricsLive {
		t.Fatalf("events %+v", evs)
	}
	if d := evs[0].Data.(events.AgentConnectionChangedData); !d.Online || d.AgentID != ag.AgentID || d.AssetID != ag.AssetID {
		t.Fatalf("connection event %+v", d)
	}

	// Inventory owns the other interface columns: a rate update keeps them.
	h.exec(`UPDATE asset_interfaces SET mac = 'aa:bb:cc:dd:ee:ff', mtu = 1500 WHERE asset_id = $1`, ag.AssetID)
	rep := sampleReport()
	rep.Metrics.Interfaces[0].RxBps = 5_000
	rep.Metrics.Interfaces = append(rep.Metrics.Interfaces, protocol.InterfaceMetrics{Name: "eth0", RxBps: 1},
		protocol.InterfaceMetrics{Name: "", RxBps: 1})
	rep.Guests = []protocol.GuestReport{{ExternalRef: "docker:abc", State: "running", CPUPercent: 3}}
	rep.Capabilities = nil              // omitted: the stored list is kept
	time.Sleep(1100 * time.Millisecond) // a new second → a new sample row
	h.report(ag.AgentToken, rep)
	var mac string
	h.scalar(&ifRx, `SELECT rx_bps FROM asset_interfaces WHERE asset_id = $1 AND name = 'eth0'`, ag.AssetID)
	h.scalar(&mac, `SELECT mac FROM asset_interfaces WHERE asset_id = $1 AND name = 'eth0'`, ag.AssetID)
	h.scalar(&caps, `SELECT array_to_string(capabilities, ',') FROM agents WHERE id = $1`, ag.AgentID)
	if ifRx != 5_000 || mac != "aa:bb:cc:dd:ee:ff" || caps != "docker,zfs" {
		t.Fatalf("after update rx=%d mac=%s caps=%s", ifRx, mac, caps)
	}
	var samples int
	h.scalar(&samples, `SELECT count(*) FROM metric_samples WHERE asset_id = $1`, ag.AssetID)
	if samples != 2 || h.disc.guestCalls != 1 || h.disc.guests[0].ExternalRef != "docker:abc" {
		t.Fatalf("samples=%d guest calls=%d", samples, h.disc.guestCalls)
	}
	for _, e := range drain(sub) {
		if e.Type == events.AgentConnectionChanged {
			t.Fatal("online published twice")
		}
	}

	// A report with an inventory is reconciled and recorded.
	rep = sampleReport()
	rep.Inventory = &protocol.Inventory{Host: protocol.HostInfo{Hostname: "web-01.lan", OS: "linux", Arch: "arm64"},
		Interfaces: []protocol.NetInterface{}, Filesystems: []protocol.Filesystem{}, Guests: []protocol.Guest{},
		Containers: []protocol.Container{}, StoragePools: []protocol.StoragePool{}}
	if out := h.report(ag.AgentToken, rep); out.RequestInventory {
		t.Fatal("inventory requested right after one was sent")
	}
	var host, arch string
	var invSet bool
	h.scalar(&host, `SELECT hostname FROM agents WHERE id = $1`, ag.AgentID)
	h.scalar(&arch, `SELECT arch FROM agents WHERE id = $1`, ag.AgentID)
	h.scalar(&invSet, `SELECT last_inventory_at IS NOT NULL FROM agents WHERE id = $1`, ag.AgentID)
	if len(h.disc.inventories) != 1 || h.disc.inventories[0] != ag.AssetID || host != "web-01.lan" || arch != "arm64" || !invSet {
		t.Fatalf("inventory calls=%v host=%s arch=%s set=%v", h.disc.inventories, host, arch, invSet)
	}
	if out := h.report(ag.AgentToken, sampleReport()); out.RequestInventory {
		t.Fatal("fresh inventory requested again")
	}
	h.exec(`UPDATE agents SET last_inventory_at = now() - interval '2 hours' WHERE id = $1`, ag.AgentID)
	if out := h.report(ag.AgentToken, sampleReport()); !out.RequestInventory {
		t.Fatal("stale inventory not requested")
	}

	// A failing reconciliation keeps the report successful and does not loop.
	h.disc.invErr = errors.New("boom")
	if out := h.report(ag.AgentToken, rep); out.RequestInventory {
		t.Fatal("failed inventory triggers an immediate re-send")
	}
	h.scalar(&invSet, `SELECT last_inventory_at < now() - interval '1 hour' FROM agents WHERE id = $1`, ag.AgentID)
	if !invSet {
		t.Fatal("failed inventory recorded as applied")
	}

	// The server-pushed config follows PATCH /agents/{id}.
	h.admin.Do(http.MethodPatch, "/api/v1/agents/"+ag.AgentID, map[string]any{"report_interval_seconds": 30,
		"collect_docker": false}).Expect(t, http.StatusOK)
	if out := h.report(ag.AgentToken, sampleReport()); out.Config.ReportIntervalSeconds != 30 || out.Config.CollectDocker {
		t.Fatalf("pushed config %+v", out.Config)
	}
}

func TestReportAuthAndLimits(t *testing.T) {
	h := newHarness(t)
	ag := h.enrolledAgent("db-01")
	rep := sampleReport()
	api := "idt_" + strings.Repeat("a", 40)

	for name, bearer := range map[string]string{
		"none": "", "malformed": "ida_short", "unknown": protocol.AgentTokenPrefix + strings.Repeat("Q", 40),
		"api token": api, "enrollment token": protocol.EnrollmentTokenPrefix + strings.Repeat("Q", 40),
	} {
		res := h.agent(agentCall{path: protocol.PathReport, body: rep, bearer: bearer})
		if res.Status != http.StatusUnauthorized || res.ErrorCode() != "unauthorized" {
			t.Errorf("%s: %d %s", name, res.Status, res.Body)
		}
	}

	for _, v := range []int{0, protocol.Version + 1} {
		bad := sampleReport()
		bad.ProtocolVersion = v
		res := h.agent(agentCall{path: protocol.PathReport, body: bad, bearer: ag.AgentToken})
		if res.Status != http.StatusUpgradeRequired || res.ErrorCode() != "unsupported_protocol" {
			t.Fatalf("protocol %d: %d %s", v, res.Status, res.Body)
		}
	}

	// Zip bomb: a small compressed body expanding beyond MaxReportBytes.
	bomb := `{"protocol_version":1,"agent_version":"` + strings.Repeat("A", protocol.MaxReportBytes) + `"}`
	res := h.agent(agentCall{path: protocol.PathReport, raw: gzipBytes(t, []byte(bomb)), enc: "gzip", bearer: ag.AgentToken})
	if res.Status != http.StatusRequestEntityTooLarge || res.ErrorCode() != "payload_too_large" {
		t.Fatalf("bomb: %d %s", res.Status, res.Body)
	}

	// Inventory lists beyond the protocol limits → 413 (the agent resends without inventory).
	big := sampleReport()
	big.Inventory = &protocol.Inventory{Interfaces: make([]protocol.NetInterface, protocol.MaxInterfaces+1)}
	if res := h.agent(agentCall{path: protocol.PathReport, body: big, bearer: ag.AgentToken}); res.Status != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized inventory: %d", res.Status)
	}
	// Live lists are trimmed instead.
	many := sampleReport()
	for i := range protocol.MaxInterfaces + 50 {
		many.Metrics.Interfaces = append(many.Metrics.Interfaces, protocol.InterfaceMetrics{Name: "veth" + strconv.Itoa(i), RxBps: 7})
	}
	h.exec(`INSERT INTO asset_interfaces (asset_id, name)
		SELECT $1, 'veth' || i FROM generate_series(0, $2::int - 1) AS i`, ag.AssetID, protocol.MaxInterfaces+50)
	h.report(ag.AgentToken, many)
	var ifaces, updated int
	h.scalar(&ifaces, `SELECT count(*) FROM asset_interfaces WHERE asset_id = $1`, ag.AssetID)
	h.scalar(&updated, `SELECT count(*) FROM asset_interfaces WHERE asset_id = $1 AND rx_bps = 7`, ag.AssetID)
	if ifaces != protocol.MaxInterfaces+50 || updated != protocol.MaxInterfaces-1 {
		t.Fatalf("%d interface rows (rates only update existing rows), %d veth rates updated", ifaces, updated)
	}

	// Per-agent rate limit: the burst is spent by now (the 401s above did not
	// count: they were not authenticated as this agent).
	var limited *http.Response
	for i := range 20 {
		res := h.agent(agentCall{path: protocol.PathReport, body: rep, bearer: ag.AgentToken})
		if res.Status == http.StatusTooManyRequests {
			limited = &http.Response{StatusCode: res.Status, Header: res.Header}
			if res.ErrorCode() != "rate_limited" {
				t.Fatalf("code %q", res.ErrorCode())
			}
			break
		}
		if res.Status != http.StatusOK {
			t.Fatalf("report %d: %d %s", i, res.Status, res.Body)
		}
	}
	if limited == nil {
		t.Fatal("never rate limited")
	}
	if ra, err := strconv.Atoi(limited.Header.Get("Retry-After")); err != nil || ra < 1 || ra > 3 {
		t.Fatalf("Retry-After %q", limited.Header.Get("Retry-After"))
	}
	// Another agent is unaffected.
	other := h.enrolledAgent("db-02")
	h.report(other.AgentToken, rep)

	// Revoked agents are refused.
	h.admin.Do(http.MethodPost, "/api/v1/agents/"+other.AgentID+"/revoke", nil).Expect(t, http.StatusOK)
	if res := h.agent(agentCall{path: protocol.PathReport, body: rep, bearer: other.AgentToken}); res.Status != http.StatusUnauthorized {
		t.Fatalf("revoked agent: %d", res.Status)
	}
}

func TestConnectionWatcher(t *testing.T) {
	h := newHarness(t)
	ag := h.enrolledAgent("edge-01")
	h.report(ag.AgentToken, sampleReport())
	sub := h.subscribe(events.AgentConnectionChanged)
	ctx := context.Background()

	if err := h.mod.watchConnections(ctx); err != nil { // initialisation: no event
		t.Fatal(err)
	}
	if evs := drain(sub); len(evs) != 0 {
		t.Fatalf("initialisation published %v", evs)
	}
	// Silent for longer than 3 intervals + 5 s → offline.
	h.exec(`UPDATE agents SET last_seen_at = now() - interval '1 minute' WHERE id = $1`, ag.AgentID)
	_ = h.mod.watchConnections(ctx)
	evs := drain(sub)
	if len(evs) != 1 || evs[0].Data.(events.AgentConnectionChangedData).Online {
		t.Fatalf("offline events %v", evs)
	}
	_ = h.mod.watchConnections(ctx)
	if evs := drain(sub); len(evs) != 0 {
		t.Fatalf("offline published twice: %v", evs)
	}
	// The next report publishes online immediately, the watcher does not repeat it.
	h.report(ag.AgentToken, sampleReport())
	_ = h.mod.watchConnections(ctx)
	evs = drain(sub)
	if len(evs) != 1 || !evs[0].Data.(events.AgentConnectionChangedData).Online {
		t.Fatalf("online events %v", evs)
	}
	// Deleting an online agent publishes offline.
	h.admin.Do(http.MethodDelete, "/api/v1/agents/"+ag.AgentID, nil).Expect(t, http.StatusNoContent)
	_ = h.mod.watchConnections(ctx)
	evs = drain(sub)
	if len(evs) != 1 || evs[0].Data.(events.AgentConnectionChangedData).Online ||
		evs[0].Data.(events.AgentConnectionChangedData).AssetID != ag.AssetID {
		t.Fatalf("deletion events %v", evs)
	}
}
