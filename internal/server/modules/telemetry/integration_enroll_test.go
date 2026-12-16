package telemetry

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/M4xyll/InfraDash/internal/server/auth/authtest"
	"github.com/M4xyll/InfraDash/internal/server/events"
	"github.com/M4xyll/InfraDash/pkg/protocol"
)

func TestEnrollCreatesAssetAndAgent(t *testing.T) {
	h := newHarness(t)
	sub := h.subscribe(events.AssetCreated, events.AssetUpdated)
	tok := h.createToken(map[string]any{"name": "web"})
	if !strings.HasPrefix(tok.Secret, protocol.EnrollmentTokenPrefix) || len(tok.Secret) != 44 {
		t.Fatalf("secret %q", tok.Secret)
	}
	if tok.Install.Command != "(echo INFRADASH_ENROLL_TOKEN="+tok.Secret+"; curl -fsSL "+testPublicURL+"/install.sh) | sudo bash -s" {
		t.Fatalf("install command %q", tok.Install.Command)
	}

	res := h.agent(agentCall{path: protocol.PathEnroll, body: enrollRequest(tok.Secret, "web-01")}).Expect(t, http.StatusCreated)
	var raw json.RawMessage
	res.JSON(t, &raw)
	assertExactKeys(t, "EnrollResponse", raw, "agent_id", "agent_token", "asset_id", "asset_name", "config")
	var out protocol.EnrollResponse
	res.JSON(t, &out)
	if !strings.HasPrefix(out.AgentToken, protocol.AgentTokenPrefix) || out.AssetName != "web-01" ||
		out.Config.ReportIntervalSeconds != 10 || out.Config.InventoryIntervalSeconds != 300 || !out.Config.CollectDocker {
		t.Fatalf("enroll response %+v", out)
	}

	var kind, source, os string
	var cores int
	h.scalar(&kind, `SELECT kind FROM assets WHERE id = $1`, out.AssetID)
	h.scalar(&source, `SELECT source FROM assets WHERE id = $1`, out.AssetID)
	h.scalar(&os, `SELECT os FROM assets WHERE id = $1`, out.AssetID)
	h.scalar(&cores, `SELECT cpu_cores FROM assets WHERE id = $1`, out.AssetID)
	if kind != "server" || source != "agent" || os != "debian 12" || cores != 8 {
		t.Fatalf("asset %s %s %q %d", kind, source, os, cores)
	}
	// Only the hash of the agent secret is stored.
	var stored int
	h.scalar(&stored, `SELECT count(*) FROM agents WHERE id = $1 AND token_hash = sha256($2::bytea) AND enrolled_via = $3`,
		out.AgentID, []byte(out.AgentToken), tok.Token.ID)
	if stored != 1 {
		t.Fatal("agent secret hash not stored")
	}
	var actor string
	h.scalar(&actor, `SELECT actor_type FROM audit_logs WHERE action = 'agent.enroll' AND success`)
	if actor != "agent" {
		t.Fatalf("audit actor %q", actor)
	}
	var meta string
	h.scalar(&meta, `SELECT metadata::text FROM audit_logs WHERE action = 'agent.enroll' AND success`)
	if strings.Contains(meta, tok.Secret) || strings.Contains(meta, out.AgentToken) {
		t.Fatal("secret in audit metadata")
	}
	evs := drain(sub)
	if len(evs) != 1 || evs[0].Type != events.AssetCreated {
		t.Fatalf("events %+v", evs)
	}
	if d := evs[0].Data.(events.InventoryChangedData); d.AssetID != out.AssetID || d.Kind != "server" {
		t.Fatalf("event data %+v", d)
	}
}

func TestEnrollTokenRejections(t *testing.T) {
	h := newHarness(t)
	ip := func(i int) string { return fmt.Sprintf("198.51.100.%d", i+1) }

	single := h.createToken(map[string]any{})
	h.enroll(enrollRequest(single.Secret, "a"), ip(0))
	// Single use: the second enrollment is refused with the generic answer.
	res := h.agent(agentCall{path: protocol.PathEnroll, body: enrollRequest(single.Secret, "b"), ip: ip(1)})
	res.Expect(t, http.StatusUnauthorized)
	generic := string(res.Body)
	if res.ErrorCode() != "invalid_token" {
		t.Fatalf("code %q", res.ErrorCode())
	}

	expired := h.createToken(map[string]any{})
	h.exec(`UPDATE agent_enrollment_tokens SET expires_at = now() - interval '1 second' WHERE id = $1`, expired.Token.ID)
	revoked := h.createToken(map[string]any{})
	h.admin.Do(http.MethodDelete, "/api/v1/agents/enrollment-tokens/"+revoked.Token.ID, nil).Expect(t, http.StatusNoContent)
	unknown := protocol.EnrollmentTokenPrefix + strings.Repeat("x", 40)

	for i, secret := range []string{expired.Secret, revoked.Secret, unknown, "garbage"} {
		res := h.agent(agentCall{path: protocol.PathEnroll, body: enrollRequest(secret, "c"), ip: ip(2 + i)})
		res.Expect(t, http.StatusUnauthorized)
		if string(res.Body) != generic {
			t.Errorf("token %d: answer %s differs from %s", i, res.Body, generic)
		}
	}
	var agents int
	h.scalar(&agents, `SELECT count(*) FROM agents`)
	if agents != 1 {
		t.Fatalf("%d agents", agents)
	}
	if n := authtest.CountAudit(t, h.pool, "agent.enroll", false); n != 5 {
		t.Fatalf("%d failed enrollments audited", n)
	}

	// Multi-use tokens allow exactly max_uses enrollments.
	multi := h.createToken(map[string]any{"max_uses": 2})
	h.enroll(enrollRequest(multi.Secret, "m1"), ip(6))
	h.enroll(enrollRequest(multi.Secret, "m2"), ip(7))
	h.agent(agentCall{path: protocol.PathEnroll, body: enrollRequest(multi.Secret, "m3"), ip: ip(8)}).Expect(t, http.StatusUnauthorized)
	var uses int
	h.scalar(&uses, `SELECT use_count FROM agent_enrollment_tokens WHERE id = $1`, multi.Token.ID)
	if uses != 2 {
		t.Fatalf("use_count %d", uses)
	}

	// Unsupported protocol version.
	req := enrollRequest(multi.Secret, "x")
	req.ProtocolVersion = protocol.Version + 1
	if res := h.agent(agentCall{path: protocol.PathEnroll, body: req, ip: ip(9)}); res.Status != http.StatusUpgradeRequired ||
		res.ErrorCode() != "unsupported_protocol" {
		t.Fatalf("protocol: %d %s", res.Status, res.Body)
	}
}

func TestEnrollConflictAndReplacement(t *testing.T) {
	h := newHarness(t)
	server := h.insertAsset("server", "srv-1", "manual", nil)
	first := h.createToken(map[string]any{"asset_id": server})
	second := h.createToken(map[string]any{"asset_id": server})
	if first.Token.Asset == nil || first.Token.Asset.ID != server || first.Token.AssetKind != "server" {
		t.Fatalf("token binding %+v", first.Token)
	}
	a := h.enroll(enrollRequest(first.Secret, "srv-1"), "")
	if a.AssetID != server {
		t.Fatalf("bound token enrolled into %s", a.AssetID)
	}
	// The asset now has an active agent: a new token cannot target it...
	if res := h.admin.Do(http.MethodPost, "/api/v1/agents/enrollment-tokens", map[string]any{"asset_id": server}); res.Status != 422 {
		t.Fatalf("token for asset with agent: %d", res.Status)
	}
	// ...and an older token answers 409 without consuming a use.
	res := h.agent(agentCall{path: protocol.PathEnroll, body: enrollRequest(second.Secret, "srv-1")})
	if res.Status != http.StatusConflict || res.ErrorCode() != "conflict" {
		t.Fatalf("conflict: %d %s", res.Status, res.Body)
	}
	var uses int
	h.scalar(&uses, `SELECT use_count FROM agent_enrollment_tokens WHERE id = $1`, second.Token.ID)
	if uses != 0 {
		t.Fatal("failed enrollment consumed the token")
	}

	// Once revoked, the agent is replaced by the next enrollment.
	h.admin.Do(http.MethodPost, "/api/v1/agents/"+a.AgentID+"/revoke", nil).Expect(t, http.StatusOK)
	b := h.enroll(enrollRequest(second.Secret, "srv-1"), "")
	if b.AssetID != server || b.AgentID == a.AgentID {
		t.Fatalf("replacement %+v", b)
	}
	var n int
	h.scalar(&n, `SELECT count(*) FROM agents WHERE asset_id = $1`, server)
	if n != 1 {
		t.Fatalf("%d agents on the asset", n)
	}
	// The old secret no longer authenticates.
	rep := sampleReport()
	h.agent(agentCall{path: protocol.PathReport, body: rep, bearer: a.AgentToken}).Expect(t, http.StatusUnauthorized)
	h.agent(agentCall{path: protocol.PathReport, body: rep, bearer: b.AgentToken}).Expect(t, http.StatusOK)
}

func TestEnrollAutoLink(t *testing.T) {
	h := newHarness(t)
	node := h.insertAsset("server", "pve-1", "proxmox", nil)
	vmMAC := h.insertAsset("vm", "guest-by-mac", "proxmox", &node)
	h.exec(`INSERT INTO asset_interfaces (asset_id, name, mac) VALUES ($1, 'net0', 'bc:24:11:aa:bb:cc')`, vmMAC)
	vmName := h.insertAsset("vm", "Guest-By-Name", "proxmox", &node)
	vmIP := h.insertAsset("vm", "guest-by-ip-mac", "proxmox", &node)
	h.exec(`INSERT INTO ip_addresses (address, status, asset_id, mac, source) VALUES ('10.0.0.5/32', 'assigned', $1, 'BC:24:11:00:00:05', 'proxmox')`, vmIP)
	// Two VMs with the same name are ambiguous: never auto-linked.
	h.insertAsset("vm", "twin", "proxmox", &node)
	h.insertAsset("vm", "twin", "proxmox", &node)
	// A manual VM is never auto-linked.
	h.insertAsset("vm", "manual-vm", "manual", &node)
	// A node created by the agentless integration gets the agent of the node.
	h.exec(`UPDATE assets SET hostname = 'pve-1.lan' WHERE id = $1`, node)

	tok := h.createToken(map[string]any{"max_uses": 10})
	cases := []struct {
		host string
		macs []string
		want string
	}{
		{"whatever", []string{"BC:24:11:AA:BB:CC"}, vmMAC}, // MAC wins over hostname
		{"guest-by-name", []string{"02:00:00:00:00:01"}, vmName},
		{"other", []string{"bc-24-11-00-00-05"}, vmIP},
		{"PVE-1.lan", nil, node},
	}
	for i, c := range cases {
		out := h.enroll(enrollRequest(tok.Secret, c.host, c.macs...), fmt.Sprintf("203.0.113.%d", i+1))
		if out.AssetID != c.want {
			t.Fatalf("%s linked to %s, want %s", c.host, out.AssetID, c.want)
		}
	}
	// Already linked VM (active agent): a matching MAC creates a new server instead.
	out := h.enroll(enrollRequest(tok.Secret, "dup", "bc:24:11:aa:bb:cc"), "203.0.113.10")
	if out.AssetID == vmMAC {
		t.Fatal("linked to a VM that already has an active agent")
	}
	for _, host := range []string{"twin", "manual-vm"} {
		out := h.enroll(enrollRequest(tok.Secret, host), "203.0.113.20")
		var kind, source string
		h.scalar(&kind, `SELECT kind FROM assets WHERE id = $1`, out.AssetID)
		h.scalar(&source, `SELECT source FROM assets WHERE id = $1`, out.AssetID)
		if kind != "server" || source != "agent" {
			t.Fatalf("%s: linked to %s/%s", host, kind, source)
		}
	}
	var links []string
	rows, err := h.pool.Query(t.Context(), `SELECT metadata->>'link' FROM audit_logs WHERE action = 'agent.enroll' AND success ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var l string
		_ = rows.Scan(&l)
		links = append(links, l)
	}
	rows.Close()
	if strings.Join(links, ",") != "mac,hostname,mac,proxmox_node,created,created,created" {
		t.Fatalf("audited links %v", links)
	}
}

func TestEnrollVMToken(t *testing.T) {
	h := newHarness(t)
	parent := h.insertAsset("server", "host", "manual", nil)
	var loc string
	h.scalar(&loc, `INSERT INTO locations (name) VALUES ('DC1') RETURNING id`)
	h.exec(`UPDATE assets SET location_id = $1 WHERE id = $2`, loc, parent)

	tok := h.createToken(map[string]any{"asset_kind": "vm", "parent_asset_id": parent})
	if tok.Token.ParentAsset == nil || tok.Token.ParentAsset.ID != parent || tok.Token.AssetKind != "vm" {
		t.Fatalf("token %+v", tok.Token)
	}
	req := enrollRequest(tok.Secret, "ct-1")
	req.Host.Virtualization = "lxc"
	out := h.enroll(req, "")
	var kind, subtype, gotParent, gotLoc string
	h.scalar(&kind, `SELECT kind FROM assets WHERE id = $1`, out.AssetID)
	h.scalar(&subtype, `SELECT subtype FROM assets WHERE id = $1`, out.AssetID)
	h.scalar(&gotParent, `SELECT parent_id::text FROM assets WHERE id = $1`, out.AssetID)
	h.scalar(&gotLoc, `SELECT location_id::text FROM assets WHERE id = $1`, out.AssetID)
	if kind != "vm" || subtype != "lxc" || gotParent != parent || gotLoc != loc {
		t.Fatalf("vm asset %s/%s parent %s loc %s", kind, subtype, gotParent, gotLoc)
	}
}

func TestEnrollStandaloneVMToken(t *testing.T) {
	h := newHarness(t)
	var loc string
	h.scalar(&loc, `INSERT INTO locations (name) VALUES ('DC1') RETURNING id`)

	tok := h.createToken(map[string]any{"asset_kind": "vm", "location_id": loc})
	if tok.Token.ParentAsset != nil {
		t.Fatalf("token %+v", tok.Token)
	}
	req := enrollRequest(tok.Secret, "ct-1")
	out := h.enroll(req, "")
	var kind, subtype, parent, gotLoc string
	h.scalar(&kind, `SELECT kind FROM assets WHERE id = $1`, out.AssetID)
	h.scalar(&subtype, `SELECT subtype FROM assets WHERE id = $1`, out.AssetID)
	h.scalar(&parent, `SELECT coalesce(parent_id::text, '') FROM assets WHERE id = $1`, out.AssetID)
	h.scalar(&gotLoc, `SELECT location_id::text FROM assets WHERE id = $1`, out.AssetID)
	if kind != "vm" || subtype != "vm" || parent != "" || gotLoc != loc {
		t.Fatalf("standalone vm asset %s/%s parent %q loc %s", kind, subtype, parent, gotLoc)
	}
}

func TestEnrollRateLimit(t *testing.T) {
	h := newHarness(t)
	body := enrollRequest(protocol.EnrollmentTokenPrefix+strings.Repeat("z", 40), "x")
	for i := range enrollPerMinute {
		if res := h.agent(agentCall{path: protocol.PathEnroll, body: body, ip: "192.0.2.77"}); res.Status != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i, res.Status)
		}
	}
	res := h.agent(agentCall{path: protocol.PathEnroll, body: body, ip: "192.0.2.77"})
	if res.Status != http.StatusTooManyRequests || res.ErrorCode() != "rate_limited" || res.Header.Get("Retry-After") == "" {
		t.Fatalf("11th attempt: %d %s", res.Status, res.Body)
	}
	// Other addresses are not affected.
	h.agent(agentCall{path: protocol.PathEnroll, body: body, ip: "192.0.2.78"}).Expect(t, http.StatusUnauthorized)
}
