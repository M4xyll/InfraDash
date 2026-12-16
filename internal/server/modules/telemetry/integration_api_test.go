package telemetry

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/M4xyll/InfraDash/internal/server/auth/authtest"
)

var agentKeys = []string{"id", "asset", "status", "online", "version", "protocol_version", "os", "arch", "hostname",
	"capabilities", "report_interval_seconds", "collect_docker", "collect_proxmox", "last_seen_at", "last_ip",
	"last_inventory_at", "created_at", "updated_at"}

var tokenKeys = []string{"id", "name", "token_prefix", "asset", "asset_kind", "parent_asset", "location", "max_uses",
	"use_count", "expires_at", "revoked_at", "created_at", "state"}

func TestAgentsAPI(t *testing.T) {
	h := newHarness(t)
	a := h.enrolledAgent("alpha")
	b := h.enrolledAgent("bravo")
	h.report(a.AgentToken, sampleReport())

	var raw struct {
		Items  []json.RawMessage `json:"items"`
		Total  int               `json:"total"`
		Limit  int               `json:"limit"`
		Offset int               `json:"offset"`
	}
	h.admin.Do(http.MethodGet, "/api/v1/agents", nil).Expect(t, http.StatusOK).JSON(t, &raw)
	if raw.Total != 2 || len(raw.Items) != 2 || raw.Limit != 50 {
		t.Fatalf("list %+v", raw)
	}
	assertExactKeys(t, "Agent", raw.Items[0], agentKeys...)
	assertExactKeys(t, "Agent.asset", json.RawMessage(mustField(t, raw.Items[0], "asset")), "id", "kind", "name", "status")
	// Never-seen agents have explicit nulls.
	var never map[string]any
	_ = json.Unmarshal(raw.Items[1], &never)
	if never["last_seen_at"] != nil || never["last_ip"] != nil || never["last_inventory_at"] != nil {
		t.Fatalf("bravo nulls %v", never)
	}

	var list struct {
		Items []Agent `json:"items"`
		Total int     `json:"total"`
	}
	h.admin.Do(http.MethodGet, "/api/v1/agents?online=true", nil).Expect(t, http.StatusOK).JSON(t, &list)
	if list.Total != 1 || list.Items[0].ID != a.AgentID || !list.Items[0].Online || *list.Items[0].LastIP != "192.0.2.50" {
		t.Fatalf("online filter %+v", list)
	}
	h.admin.Do(http.MethodGet, "/api/v1/agents?q=brav", nil).Expect(t, http.StatusOK).JSON(t, &list)
	if list.Total != 1 || list.Items[0].ID != b.AgentID {
		t.Fatalf("search %+v", list)
	}
	// Searching by the agent UUID (the "Open in agent" deep link).
	h.admin.Do(http.MethodGet, "/api/v1/agents?q="+a.AgentID, nil).Expect(t, http.StatusOK).JSON(t, &list)
	if list.Total != 1 || list.Items[0].ID != a.AgentID {
		t.Fatalf("search by id %+v", list)
	}
	h.admin.Do(http.MethodGet, "/api/v1/agents?q=%25", nil).Expect(t, http.StatusOK).JSON(t, &list)
	if list.Total != 0 {
		t.Fatal("LIKE wildcard not escaped")
	}
	h.admin.Do(http.MethodGet, "/api/v1/agents?limit=1&offset=1", nil).Expect(t, http.StatusOK).JSON(t, &list)
	if list.Total != 2 || len(list.Items) != 1 || list.Items[0].ID != b.AgentID {
		t.Fatalf("pagination %+v", list)
	}
	for _, q := range []string{"status=gone", "online=maybe", "limit=0"} {
		h.admin.Do(http.MethodGet, "/api/v1/agents?"+q, nil).Expect(t, http.StatusUnprocessableEntity)
	}

	var ag Agent
	h.admin.Do(http.MethodGet, "/api/v1/agents/"+a.AgentID, nil).Expect(t, http.StatusOK).JSON(t, &ag)
	if ag.Asset.ID != a.AssetID || ag.Asset.Kind != "server" || ag.Version != "1.0.1" || ag.Hostname != "alpha" ||
		ag.OS != "linux" || len(ag.Capabilities) != 2 {
		t.Fatalf("agent %+v", ag)
	}
	h.admin.Do(http.MethodGet, "/api/v1/agents/00000000-0000-4000-8000-000000000000", nil).Expect(t, http.StatusNotFound)
	h.admin.Do(http.MethodGet, "/api/v1/agents/not-a-uuid", nil).Expect(t, http.StatusNotFound)

	// PATCH
	h.admin.Do(http.MethodPatch, "/api/v1/agents/"+a.AgentID, map[string]any{"report_interval_seconds": 4}).
		Expect(t, http.StatusUnprocessableEntity)
	h.admin.Do(http.MethodPatch, "/api/v1/agents/"+a.AgentID, map[string]any{"unknown": 1}).
		Expect(t, http.StatusUnprocessableEntity)
	h.admin.Do(http.MethodPatch, "/api/v1/agents/"+a.AgentID, map[string]any{"report_interval_seconds": 60,
		"collect_proxmox": false}).Expect(t, http.StatusOK).JSON(t, &ag)
	if ag.ReportIntervalSeconds != 60 || ag.CollectProxmox || !ag.CollectDocker {
		t.Fatalf("patched %+v", ag)
	}
	h.admin.Do(http.MethodPatch, "/api/v1/agents/"+a.AgentID, map[string]any{"report_interval_seconds": 60}).Expect(t, http.StatusOK)

	// Revoke (idempotent) and delete.
	h.admin.Do(http.MethodPost, "/api/v1/agents/"+b.AgentID+"/revoke", nil).Expect(t, http.StatusOK).JSON(t, &ag)
	if ag.Status != "revoked" || ag.Online {
		t.Fatalf("revoked %+v", ag)
	}
	h.admin.Do(http.MethodPost, "/api/v1/agents/"+b.AgentID+"/revoke", nil).Expect(t, http.StatusOK)
	h.admin.Do(http.MethodGet, "/api/v1/agents?status=revoked", nil).Expect(t, http.StatusOK).JSON(t, &list)
	if list.Total != 1 || list.Items[0].ID != b.AgentID {
		t.Fatalf("status filter %+v", list)
	}
	h.admin.Do(http.MethodDelete, "/api/v1/agents/"+b.AgentID, nil).Expect(t, http.StatusNoContent)
	h.admin.Do(http.MethodDelete, "/api/v1/agents/"+b.AgentID, nil).Expect(t, http.StatusNotFound)
	var assetKept int
	h.scalar(&assetKept, `SELECT count(*) FROM assets WHERE id = $1`, b.AssetID)
	if assetKept != 1 {
		t.Fatal("asset deleted with its agent")
	}

	for action, n := range map[string]int{"agent.update": 1, "agent.revoke": 1, "agent.delete": 1} {
		if got := authtest.CountAudit(t, h.pool, action, true); got != n {
			t.Errorf("%s audited %d times, want %d", action, got, n)
		}
	}
	var changes string
	h.scalar(&changes, `SELECT metadata->'changes'->'report_interval_seconds'->>'to' FROM audit_logs WHERE action = 'agent.update'`)
	if changes != "60" {
		t.Fatalf("audit changes %q", changes)
	}
}

func mustField(t *testing.T, raw json.RawMessage, field string) []byte {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m[field]
}

func TestEnrollmentTokensAPI(t *testing.T) {
	h := newHarness(t)
	server := h.insertAsset("server", "srv", "manual", nil)
	vm := h.insertAsset("vm", "vm", "manual", &server)
	var loc string
	h.scalar(&loc, `INSERT INTO locations (name) VALUES ('Paris') RETURNING id`)

	res := h.admin.Do(http.MethodPost, "/api/v1/agents/enrollment-tokens", map[string]any{
		"name": "batch", "max_uses": 5, "expires_in_hours": 48, "location_id": loc,
	}).Expect(t, http.StatusCreated)
	var raw struct {
		Token   json.RawMessage `json:"token"`
		Secret  string          `json:"secret"`
		Install json.RawMessage `json:"install"`
	}
	res.JSON(t, &raw)
	assertExactKeys(t, "EnrollmentToken", raw.Token, tokenKeys...)
	assertExactKeys(t, "InstallCommands", raw.Install, "command", "premium_command", "uninstall_command")
	var created CreatedEnrollmentToken
	res.JSON(t, &created)
	tk := created.Token
	if tk.Name != "batch" || tk.MaxUses != 5 || tk.State != "active" || tk.Location == nil || tk.Location.Name != "Paris" ||
		tk.Asset != nil || tk.ParentAsset != nil || tk.AssetKind != "server" || !strings.HasPrefix(created.Secret, tk.TokenPrefix) ||
		len(tk.TokenPrefix) != 12 {
		t.Fatalf("token %+v", tk)
	}
	if !strings.HasSuffix(created.Install.PremiumCommand, " --premium") ||
		created.Install.UninstallCommand != "curl -fsSL "+testPublicURL+"/install.sh | sudo bash -s -- --uninstall" {
		t.Fatalf("install %+v", created.Install)
	}
	var hashOnly int
	h.scalar(&hashOnly, `SELECT count(*) FROM agent_enrollment_tokens WHERE token_hash = sha256($1::bytea)`, []byte(created.Secret))
	if hashOnly != 1 {
		t.Fatal("token hash not stored")
	}
	var meta string
	h.scalar(&meta, `SELECT metadata::text FROM audit_logs WHERE action = 'agent.enrollment_token.create'`)
	if strings.Contains(meta, created.Secret) || strings.Contains(meta, created.Secret[:12]) {
		t.Fatal("secret in audit metadata")
	}

	invalid := []map[string]any{
		{"asset_kind": "container"},
		{"asset_kind": "vm", "parent_asset_id": vm},             // parent must be a server
		{"parent_asset_id": server},                             // parent only for vm
		{"asset_id": server, "parent_asset_id": server},         // binding + parent
		{"asset_id": "00000000-0000-4000-8000-000000000000"},    // unknown asset
		{"location_id": "00000000-0000-4000-8000-000000000000"}, // unknown location
		{"asset_id": "nope"},
		{"max_uses": 0}, {"max_uses": 1001}, {"expires_in_hours": 0}, {"expires_in_hours": 721},
		{"name": strings.Repeat("n", 129)}, {"name": "bad\nname"},
	}
	for _, body := range invalid {
		if res := h.admin.Do(http.MethodPost, "/api/v1/agents/enrollment-tokens", body); res.Status != http.StatusUnprocessableEntity {
			t.Errorf("%v: %d %s", body, res.Status, res.Body)
		}
	}
	vmTok := h.createToken(map[string]any{"asset_kind": "vm", "parent_asset_id": server, "asset_id": nil})
	if vmTok.Token.ParentAsset == nil || vmTok.Token.ParentAsset.ID != server {
		t.Fatalf("vm token parent: %+v", vmTok.Token)
	}
	// A standalone VM (external VPS) enrols without a host server.
	standalone := h.createToken(map[string]any{"asset_kind": "vm", "asset_id": nil})
	if standalone.Token.AssetKind != "vm" || standalone.Token.ParentAsset != nil {
		t.Fatalf("standalone vm token: %+v", standalone.Token)
	}
	h.exec(`UPDATE agent_enrollment_tokens SET expires_at = now() - interval '1 minute' WHERE id = $1`, standalone.Token.ID)
	bound := h.createToken(map[string]any{"asset_id": vm, "asset_kind": "server"})
	if bound.Token.AssetKind != "vm" || bound.Token.Asset == nil || bound.Token.Asset.Name != "vm" {
		t.Fatalf("bound token takes the asset kind: %+v", bound.Token)
	}

	// States and include_inactive.
	h.exec(`UPDATE agent_enrollment_tokens SET expires_at = now() - interval '1 minute' WHERE id = $1`, vmTok.Token.ID)
	h.admin.Do(http.MethodDelete, "/api/v1/agents/enrollment-tokens/"+bound.Token.ID, nil).Expect(t, http.StatusNoContent)
	h.admin.Do(http.MethodDelete, "/api/v1/agents/enrollment-tokens/"+bound.Token.ID, nil).Expect(t, http.StatusNoContent)
	h.admin.Do(http.MethodDelete, "/api/v1/agents/enrollment-tokens/00000000-0000-4000-8000-000000000000", nil).
		Expect(t, http.StatusNotFound)
	var items struct {
		Items []EnrollmentToken `json:"items"`
	}
	h.admin.Do(http.MethodGet, "/api/v1/agents/enrollment-tokens", nil).Expect(t, http.StatusOK).JSON(t, &items)
	if len(items.Items) != 1 || items.Items[0].ID != tk.ID {
		t.Fatalf("active tokens %+v", items.Items)
	}
	h.admin.Do(http.MethodGet, "/api/v1/agents/enrollment-tokens?include_inactive=true", nil).Expect(t, http.StatusOK).JSON(t, &items)
	states := map[string]string{}
	for _, it := range items.Items {
		states[it.ID] = it.State
	}
	if len(states) != 4 || states[vmTok.Token.ID] != "expired" || states[standalone.Token.ID] != "expired" || states[bound.Token.ID] != "revoked" || states[tk.ID] != "active" {
		t.Fatalf("states %v", states)
	}
	if n := authtest.CountAudit(t, h.pool, "agent.enrollment_token.revoke", true); n != 1 {
		t.Fatalf("revoke audited %d times", n)
	}

	// Without a usable public URL no command can be built safely.
	h.mod.cfg.PublicURL = ""
	res = h.admin.Do(http.MethodPost, "/api/v1/agents/enrollment-tokens", map[string]any{})
	if res.Status != http.StatusCreated { // falls back to the (safe) request host
		t.Fatalf("host fallback: %d", res.Status)
	}
	res.JSON(t, &created)
	if !strings.Contains(created.Install.Command, "; curl -fsSL http://example.com/install.sh) | sudo bash -s") {
		t.Fatalf("fallback command %q", created.Install.Command)
	}
}

func TestInstallInfoAndPermissions(t *testing.T) {
	h := newHarness(t)
	sum := strings.Repeat("0f", 32)
	dir := h.mod.cfg.DistDir
	_ = os.WriteFile(filepath.Join(dir, "linux-arm64-infradash-agent"), []byte("bin"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, checksumsFile), []byte(sum+"  linux-arm64-infradash-agent\n"), 0o644)

	res := h.admin.Do(http.MethodGet, "/api/v1/agents/install-info", nil).Expect(t, http.StatusOK)
	var raw json.RawMessage
	res.JSON(t, &raw)
	assertExactKeys(t, "InstallInfo", raw, "server_url", "script_url", "version", "binaries")
	var info InstallInfo
	res.JSON(t, &info)
	if info.ServerURL != testPublicURL || info.ScriptURL != testPublicURL+"/install.sh" || info.Version != "test" ||
		len(info.Binaries) != 1 || info.Binaries[0] != (InstallBinary{OS: "linux", Arch: "arm64", Binary: "infradash-agent", SHA256: sum, Size: 3}) {
		t.Fatalf("install info %+v", info)
	}

	ag := h.enrolledAgent("perm")
	tok := h.createToken(map[string]any{})
	viewer := h.viewer()
	reader := h.readOnly()
	for _, c := range []*authtest.Client{viewer, reader} {
		for _, path := range []string{"/api/v1/agents", "/api/v1/agents/" + ag.AgentID, "/api/v1/agents/install-info",
			"/api/v1/agents/enrollment-tokens", "/api/v1/metrics/live", "/api/v1/bandwidth/summary",
			"/api/v1/bandwidth/history", "/api/v1/metrics/assets/" + ag.AssetID} {
			c.Do(http.MethodGet, path, nil).Expect(t, http.StatusOK)
		}
		writes := []struct{ method, path string }{
			{http.MethodPatch, "/api/v1/agents/" + ag.AgentID},
			{http.MethodPost, "/api/v1/agents/" + ag.AgentID + "/revoke"},
			{http.MethodDelete, "/api/v1/agents/" + ag.AgentID},
			{http.MethodPost, "/api/v1/agents/enrollment-tokens"},
			{http.MethodDelete, "/api/v1/agents/enrollment-tokens/" + tok.Token.ID},
		}
		for _, w := range writes {
			if res := c.Do(w.method, w.path, map[string]any{}); res.Status != http.StatusForbidden {
				t.Errorf("%s %s: %d", w.method, w.path, res.Status)
			}
		}
	}
	// A token without metrics:read cannot read metrics.
	agentsOnly := &authtest.Client{T: t, Handler: h.h,
		Bearer: authtest.InsertAPIToken(t, h.pool, h.me.User.ID, "api", []string{"agents:read"})}
	agentsOnly.Do(http.MethodGet, "/api/v1/metrics/live", nil).Expect(t, http.StatusForbidden)
	// Anonymous callers are rejected.
	authtest.NewClient(t, h.h).Do(http.MethodGet, "/api/v1/agents", nil).Expect(t, http.StatusUnauthorized)
}
