package integrations_test

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
	"github.com/infradash/infradash/internal/server/integrationsapi"
	"github.com/infradash/infradash/internal/server/modules/integrations"
	"github.com/infradash/infradash/internal/server/settings"
)

func TestIntegrationTypesEndpoint(t *testing.T) {
	h := newHarness(t, false)
	var out httpx.Items[integrationsapi.TypeDef]
	res := h.admin.Do(http.MethodGet, "/api/v1/integrations/types", nil).Expect(t, http.StatusOK)
	res.JSON(t, &out)
	if len(out.Items) != 3 || out.Items[0].Type != "proxmox" || out.Items[1].Type != "fake_sync" || out.Items[2].Type != "ddos_fakehook" {
		t.Fatalf("types %+v", out.Items)
	}
	pve := out.Items[0]
	if pve.Category != "hypervisor" || !pve.SupportsSync || pve.SupportsWebhook || len(pve.Fields) != 5 {
		t.Fatalf("proxmox type %+v", pve)
	}
	for _, f := range pve.Fields {
		switch f.Key {
		case "token_secret":
			if !f.Secret || f.Type != "password" || !f.Required {
				t.Fatalf("token_secret %+v", f)
			}
		case "verify_tls":
			if f.Default != true || f.Secret {
				t.Fatalf("verify_tls %+v", f)
			}
		case "base_url":
			if f.Placeholder != "https://pve.example.com:8006" || !f.Required || f.Type != "url" {
				t.Fatalf("base_url %+v", f)
			}
		}
	}
	if !bytes.Contains(res.Body, []byte(`"supports_webhook":false`)) || bytes.Contains(res.Body, []byte(`"New"`)) {
		t.Fatalf("type JSON %s", res.Body)
	}
}

func TestIntegrationCRUD(t *testing.T) {
	h := newHarness(t, false)
	a := h.admin

	res := a.Do(http.MethodPost, "/api/v1/integrations", proxmoxBody("PVE Lab")).Expect(t, http.StatusCreated)
	assertExactKeys(t, "Integration", res.Body, integrationKeys...)
	if bytes.Contains(res.Body, []byte(pveSecret)) {
		t.Fatal("secret returned by the API")
	}
	for _, frag := range []string{`"last_sync_at":null`, `"webhook_url":null`, `"secret_fields_set":["token_secret"]`, `"last_error":""`} {
		if !bytes.Contains(res.Body, []byte(frag)) {
			t.Fatalf("missing %s in %s", frag, res.Body)
		}
	}
	var stamps struct {
		CreatedAt string `json:"created_at"`
		UpdatedAt string `json:"updated_at"`
	}
	res.JSON(t, &stamps)
	if !strings.HasSuffix(stamps.CreatedAt, "Z") || !strings.HasSuffix(stamps.UpdatedAt, "Z") {
		t.Fatalf("timestamps must be UTC: %+v", stamps)
	}
	var pve integrations.Integration
	res.JSON(t, &pve)
	if pve.Status != "pending" || !pve.Enabled || pve.SyncIntervalSeconds != 60 || pve.Config["verify_tls"] != true ||
		pve.Config["base_url"] != "https://pve.example.com:8006" || len(pve.Config) != 3 {
		t.Fatalf("created %+v", pve)
	}
	// Stored encrypted, bound to its row.
	var blob []byte
	h.scalar(&blob, `SELECT secret_enc FROM integrations WHERE id = $1`, pve.ID)
	if len(blob) == 0 || bytes.Contains(blob, []byte(pveSecret)) {
		t.Fatal("secret not encrypted at rest")
	}
	inst, err := integrationsapi.LoadInstance(context.Background(), h.pool, h.deps.Secrets, pve.ID)
	if err != nil || inst.Secret("token_secret") != pveSecret || inst.SyncInterval.Seconds() != 60 {
		t.Fatalf("LoadInstance %+v %v", inst, err)
	}

	// Validation and conflicts.
	for name, tc := range map[string]struct {
		body   map[string]any
		status int
		field  string
	}{
		"duplicate name":    {proxmoxBody("pve lab"), 409, ""},
		"unknown type":      {map[string]any{"type": "nope", "name": "x", "config": map[string]any{}}, 422, "type"},
		"missing type":      {map[string]any{"name": "x"}, 422, "type"},
		"empty name":        {withField(proxmoxBody(" "), "", nil), 422, "name"},
		"interval":          {withField(proxmoxBody("i"), "sync_interval_seconds", 10), 422, "sync_interval_seconds"},
		"secret in config":  {withNested(proxmoxBody("s"), "config", "token_secret", pveSecret), 422, "config.token_secret"},
		"unknown config":    {withNested(proxmoxBody("u"), "config", "colour", "red"), 422, "config.colour"},
		"config in secrets": {withNested(proxmoxBody("c"), "secrets", "token_id", "a@pve!b"), 422, "secrets.token_id"},
		"missing secret":    {withField(proxmoxBody("m"), "secrets", map[string]any{}), 422, "secrets.token_secret"},
		"bad token id":      {withNested(proxmoxBody("b"), "config", "token_id", "root@pam"), 422, "config.token_id"},
		"insecure":          {withNested(proxmoxBody("v"), "config", "verify_tls", false), 422, "config.verify_tls"},
		"bool type":         {withNested(proxmoxBody("t"), "config", "verify_tls", "maybe"), 422, "config.verify_tls"},
		"secret not string": {withField(proxmoxBody("n"), "secrets", map[string]any{"token_secret": 12}), 422, ""},
		"unknown member":    {withField(proxmoxBody("x"), "owner", "me"), 422, "owner"},
	} {
		res := a.Do(http.MethodPost, "/api/v1/integrations", tc.body)
		if res.Status != tc.status {
			t.Fatalf("%s: HTTP %d %s", name, res.Status, res.Body)
		}
		if tc.field != "" && !bytes.Contains(res.Body, []byte(`"`+tc.field+`"`)) {
			t.Fatalf("%s: no error on %s: %s", name, tc.field, res.Body)
		}
		if bytes.Contains(res.Body, []byte(pveSecret)) {
			t.Fatalf("%s: secret echoed in error", name)
		}
	}

	// List / get.
	var list httpx.Items[integrations.Integration]
	a.Do(http.MethodGet, "/api/v1/integrations", nil).Expect(t, 200).JSON(t, &list)
	if len(list.Items) != 1 || list.Items[0].ID != pve.ID || len(list.Items[0].SecretFieldsSet) != 1 {
		t.Fatalf("list %+v", list)
	}
	a.Do(http.MethodGet, "/api/v1/integrations/"+pve.ID, nil).Expect(t, 200)
	a.Do(http.MethodGet, "/api/v1/integrations/0b9c7a1e-8d7c-4b41-9a51-3f4b8f6f7a10", nil).Expect(t, 404)
	a.Do(http.MethodGet, "/api/v1/integrations/not-a-uuid", nil).Expect(t, 404)

	// PATCH: rename keeps the status; type is immutable.
	var got integrations.Integration
	a.Do(http.MethodPatch, "/api/v1/integrations/"+pve.ID, map[string]any{"name": "PVE Prod"}).Expect(t, 200).JSON(t, &got)
	if got.Name != "PVE Prod" || got.Status != "pending" || !got.UpdatedAt.After(pve.UpdatedAt) {
		t.Fatalf("rename %+v", got)
	}
	a.Do(http.MethodPatch, "/api/v1/integrations/"+pve.ID, map[string]any{"type": "fake_sync"}).Expect(t, 422)

	// PATCH secrets: "" clears (and a required secret cannot be cleared),
	// a value replaces, missing keys are kept.
	res = a.Do(http.MethodPatch, "/api/v1/integrations/"+pve.ID, map[string]any{"secrets": map[string]any{"token_secret": ""}})
	if res.Status != 422 || !bytes.Contains(res.Body, []byte("secrets.token_secret")) {
		t.Fatalf("clearing required secret: %d %s", res.Status, res.Body)
	}
	const newSecret = "11111111-2222-3333-4444-555555555555"
	h.exec(`UPDATE integrations SET status = 'error', last_error = 'old failure' WHERE id = $1`, pve.ID)
	a.Do(http.MethodPatch, "/api/v1/integrations/"+pve.ID, map[string]any{"secrets": map[string]any{"token_secret": newSecret}}).
		Expect(t, 200).JSON(t, &got)
	if got.Status != "pending" || got.LastError != "" {
		t.Fatalf("new credentials must reset the status: %+v", got)
	}
	inst, _ = integrationsapi.LoadInstance(context.Background(), h.pool, h.deps.Secrets, pve.ID)
	if inst.Secret("token_secret") != newSecret {
		t.Fatal("secret not replaced")
	}

	// PATCH config replaces the whole configuration; secrets are kept as long
	// as the API URL (a credential target) does not change.
	a.Do(http.MethodPatch, "/api/v1/integrations/"+pve.ID, map[string]any{"config": map[string]any{
		"base_url": "https://pve.example.com:8006", "token_id": "infradash@pve!dashboard", "verify_tls": false,
		"tls_fingerprint_sha256": strings.Repeat("ab:", 31) + "ab",
	}}).Expect(t, 200).JSON(t, &got)
	if got.Config["verify_tls"] != false || len(got.SecretFieldsSet) != 1 {
		t.Fatalf("config replace %+v", got)
	}
	a.Do(http.MethodPatch, "/api/v1/integrations/"+pve.ID, map[string]any{"config": map[string]any{"token_id": "x@pve!y"}}).Expect(t, 422)

	// Enabling/disabling drives the status.
	a.Do(http.MethodPatch, "/api/v1/integrations/"+pve.ID, map[string]any{"enabled": false}).Expect(t, 200).JSON(t, &got)
	if got.Status != "disabled" || got.Enabled {
		t.Fatalf("disable %+v", got)
	}
	a.Do(http.MethodPatch, "/api/v1/integrations/"+pve.ID, map[string]any{"enabled": true, "sync_interval_seconds": 300}).
		Expect(t, 200).JSON(t, &got)
	if got.Status != "pending" || got.SyncIntervalSeconds != 300 {
		t.Fatalf("enable %+v", got)
	}

	// A second integration cannot take the name of the first.
	other := h.create(fakeSyncBody("Other"))
	res = a.Do(http.MethodPatch, "/api/v1/integrations/"+other.ID, map[string]any{"name": "pve PROD"})
	if res.Status != 409 || res.ErrorCode() != "conflict" {
		t.Fatalf("rename conflict: %d %s", res.Status, res.Body)
	}

	// Delete.
	a.Do(http.MethodDelete, "/api/v1/integrations/"+pve.ID, nil).Expect(t, 204)
	a.Do(http.MethodGet, "/api/v1/integrations/"+pve.ID, nil).Expect(t, 404)
	a.Do(http.MethodDelete, "/api/v1/integrations/"+pve.ID, nil).Expect(t, 404)

	for action, want := range map[string]int{"integration.create": 2, "integration.update": 5, "integration.delete": 1} {
		if n := authtest.CountAudit(t, h.pool, action, true); n != want {
			t.Errorf("%s audit entries: %d, want %d", action, n, want)
		}
	}
	var leaks int
	h.scalar(&leaks, `SELECT count(*) FROM audit_logs WHERE metadata::text LIKE '%' || $1 || '%' OR metadata::text LIKE '%' || $2 || '%'`, pveSecret, newSecret)
	if leaks != 0 {
		t.Fatal("secret written to the audit log")
	}
}

func withField(body map[string]any, key string, val any) map[string]any {
	if key != "" {
		body[key] = val
	}
	return body
}

func withNested(body map[string]any, member, key string, val any) map[string]any {
	body[member].(map[string]any)[key] = val
	return body
}

func TestIntegrationPermissions(t *testing.T) {
	h := newHarness(t, false)
	it := h.create(fakeSyncBody("Fake"))
	viewer := h.login("viewer1", "viewer")
	operator := h.login("operator1", "operator")
	base := "/api/v1/integrations"

	for _, c := range []*struct {
		name string
		c    *authtest.Client
	}{{"viewer", viewer}, {"operator", operator}} {
		c.c.Do(http.MethodGet, base, nil).Expect(t, 200)
		c.c.Do(http.MethodGet, base+"/types", nil).Expect(t, 200)
		c.c.Do(http.MethodGet, base+"/"+it.ID, nil).Expect(t, 200)
		for _, req := range []struct{ method, path string }{
			{http.MethodPost, base}, {http.MethodPatch, base + "/" + it.ID}, {http.MethodDelete, base + "/" + it.ID},
			{http.MethodPost, base + "/" + it.ID + "/test"}, {http.MethodPost, base + "/" + it.ID + "/sync"},
		} {
			if res := c.c.Do(req.method, req.path, map[string]any{}); res.Status != 403 {
				t.Fatalf("%s %s %s: HTTP %d", c.name, req.method, req.path, res.Status)
			}
		}
	}
	if h.fake.testCalls.Load() != 0 || h.fake.syncCalls.Load() != 0 {
		t.Fatal("forbidden calls reached the runner")
	}

	// API tokens: scoped permissions, no CSRF.
	readTok := &authtest.Client{T: t, Handler: h.h, Bearer: authtest.InsertAPIToken(t, h.pool, h.me.User.ID, "api", []string{identity.PermIntegrationsRead})}
	readTok.Do(http.MethodGet, base, nil).Expect(t, 200)
	readTok.Do(http.MethodPost, base, fakeSyncBody("Tok")).Expect(t, 403)
	writeTok := &authtest.Client{T: t, Handler: h.h, Bearer: authtest.InsertAPIToken(t, h.pool, h.me.User.ID, "api", []string{identity.PermIntegrationsWrite})}
	writeTok.Do(http.MethodPost, base, fakeSyncBody("Tok")).Expect(t, 201)

	// Cookie sessions need the CSRF token.
	noCSRF := *h.admin
	noCSRF.CSRF = ""
	if res := noCSRF.Do(http.MethodPost, base, fakeSyncBody("NoCSRF")); res.Status != 403 {
		t.Fatalf("missing CSRF token: HTTP %d", res.Status)
	}
	anon := authtest.NewClient(t, h.h)
	anon.Do(http.MethodGet, base, nil).Expect(t, 401)
}

func TestWebhookURL(t *testing.T) {
	h := newHarness(t, false)
	hook := h.create(map[string]any{"type": "ddos_fakehook", "name": "Hook", "secrets": map[string]any{"signing_secret": "whsec-0123456789"}})
	if hook.WebhookURL == nil || *hook.WebhookURL != "http://example.com/api/hooks/ddos/"+hook.ID {
		t.Fatalf("webhook_url %v", hook.WebhookURL)
	}
	if err := h.deps.Settings.Set(context.Background(), settings.InstancePublicURL, "https://dash.example.org/"); err != nil {
		t.Fatal(err)
	}
	var got integrations.Integration
	h.admin.Do(http.MethodGet, "/api/v1/integrations/"+hook.ID, nil).Expect(t, 200).JSON(t, &got)
	if got.WebhookURL == nil || *got.WebhookURL != "https://dash.example.org/api/hooks/ddos/"+hook.ID {
		t.Fatalf("configured webhook_url %v", got.WebhookURL)
	}
	if len(got.Config) != 0 || got.Config == nil {
		t.Fatalf("config %v", got.Config)
	}
}
