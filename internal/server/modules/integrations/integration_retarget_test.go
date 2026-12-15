package integrations_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/server/integrationsapi"
	"github.com/infradash/infradash/internal/server/modules/integrations"
)

// TestRetargetRequiresSecrets is the regression test of the credential
// exfiltration by retargeting: a holder of integrations:write pointed a stored
// Proxmox integration at a host they control (base_url only, secrets not
// resent) and ran Test, which sent the stored API token there.
func TestRetargetRequiresSecrets(t *testing.T) {
	h := newHarness(t, false)
	a := h.admin
	it := h.create(proxmoxBody("pve"))
	path := "/api/v1/integrations/" + it.ID

	received := make(chan string, 8)
	attacker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received <- r.Header.Get("Authorization")
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer attacker.Close()
	retarget := map[string]any{"base_url": attacker.URL, "token_id": "infradash@pve!dashboard"}

	// Retarget without the secret: refused, nothing stored.
	res := a.Do(http.MethodPatch, path, map[string]any{"config": retarget})
	if res.Status != http.StatusUnprocessableEntity || res.ErrorCode() != "validation_failed" ||
		!bytes.Contains(res.Body, []byte(`"secrets.token_secret":"must be provided again when config.base_url changes"`)) {
		t.Fatalf("retarget without secrets: %d %s", res.Status, res.Body)
	}
	if bytes.Contains(res.Body, []byte(pveSecret)) {
		t.Fatal("error echoes the stored secret")
	}
	var stored integrations.Integration
	a.Do(http.MethodGet, path, nil).Expect(t, http.StatusOK).JSON(t, &stored)
	if stored.Config["base_url"] != "https://pve.example.com:8006" || !stored.UpdatedAt.Equal(it.UpdatedAt) {
		t.Fatalf("refused PATCH changed the row: %+v", stored)
	}
	// An empty secrets object is not a re-entry either.
	if r := a.Do(http.MethodPatch, path, map[string]any{"config": retarget, "secrets": map[string]any{}}); r.Status != 422 {
		t.Fatalf("retarget with an empty secrets object: %d %s", r.Status, r.Body)
	}

	// Fields that do not choose the destination stay editable without the
	// secret, which is kept.
	var got integrations.Integration
	a.Do(http.MethodPatch, path, map[string]any{
		"name": "pve renamed", "enabled": false, "sync_interval_seconds": 120,
		"config": map[string]any{
			"base_url": "https://pve.example.com:8006", "token_id": "infradash@pve!other", "verify_tls": false,
			"tls_fingerprint_sha256": strings.Repeat("ab:", 31) + "ab",
		},
	}).Expect(t, http.StatusOK).JSON(t, &got)
	if got.Name != "pve renamed" || got.Enabled || got.SyncIntervalSeconds != 120 || len(got.SecretFieldsSet) != 1 {
		t.Fatalf("non-target update: %+v", got)
	}
	inst, err := integrationsapi.LoadInstance(context.Background(), h.pool, h.deps.Secrets, it.ID)
	if err != nil || inst.Secret("token_secret") != pveSecret {
		t.Fatalf("secret not kept: %v", err)
	}

	// Retarget with the secret entered again: accepted, and only that secret
	// (known to whoever typed it) is ever sent to the new host.
	const typed = "22222222-3333-4444-5555-666666666666"
	a.Do(http.MethodPatch, path, map[string]any{"enabled": true, "config": retarget,
		"secrets": map[string]any{"token_secret": typed}}).Expect(t, http.StatusOK).JSON(t, &got)
	if got.Config["base_url"] != attacker.URL || got.Status != "pending" {
		t.Fatalf("retarget with secrets: %+v", got)
	}
	a.Do(http.MethodPost, path+"/test", nil).Expect(t, http.StatusOK)
	close(received)
	n := 0
	for auth := range received {
		n++
		if strings.Contains(auth, pveSecret) || !strings.Contains(auth, typed) {
			t.Fatalf("new host received %q", auth)
		}
	}
	if n == 0 {
		t.Fatal("the test did not reach the new host")
	}
}

// TestRetargetGenericURLField checks that the rule covers any URL field of a
// provider type (here the test type's endpoint), not only Proxmox.
func TestRetargetGenericURLField(t *testing.T) {
	h := newHarness(t, false)
	a := h.admin
	it := h.create(fakeSyncBody("fake"))
	path := "/api/v1/integrations/" + it.ID

	res := a.Do(http.MethodPatch, path, map[string]any{"config": map[string]any{"endpoint": "https://elsewhere.example"}})
	if res.Status != 422 || !bytes.Contains(res.Body, []byte(`"secrets.api_key":"must be provided again when config.endpoint changes"`)) {
		t.Fatalf("retarget without secrets: %d %s", res.Status, res.Body)
	}
	a.Do(http.MethodPatch, path, map[string]any{"config": map[string]any{"endpoint": "https://api.example.com", "mode": "b"}}).
		Expect(t, http.StatusOK)
	a.Do(http.MethodPatch, path, map[string]any{"config": map[string]any{"endpoint": "https://elsewhere.example"},
		"secrets": map[string]any{"api_key": "typed-again-0123"}}).Expect(t, http.StatusOK)
}
