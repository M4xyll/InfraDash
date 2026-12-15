package integrations_test

import (
	"bytes"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/infradash/infradash/internal/server/apitypes"
	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/modules/integrations"
)

func TestTestEndpoint(t *testing.T) {
	h := newHarness(t, false)
	a := h.admin
	const hookSecret = "whsec-0123456789"
	hook := h.create(map[string]any{"type": "ddos_fakehook", "name": "Hook", "secrets": map[string]any{"signing_secret": hookSecret}})

	// Types without sync: the test result is their health status.
	var res apitypes.OKMessage
	raw := a.Do(http.MethodPost, "/api/v1/integrations/"+hook.ID+"/test", nil).Expect(t, 200)
	raw.JSON(t, &res)
	if !res.OK || res.Message != "fake ok" || bytes.Contains(raw.Body, []byte(hookSecret)) {
		t.Fatalf("test result %s", raw.Body)
	}
	// docs/api.md §8: details is nullable, hence present.
	if !bytes.Contains(raw.Body, []byte(`"details":null`)) && !bytes.Contains(raw.Body, []byte(`"details":{`)) {
		t.Fatalf("test result without details: %s", raw.Body)
	}
	if st, _, synced := h.status(hook.ID); st != "ok" || synced {
		t.Fatalf("status %s synced=%v", st, synced)
	}
	h.fake.setFail(true)
	raw = a.Do(http.MethodPost, "/api/v1/integrations/"+hook.ID+"/test", nil).Expect(t, 200)
	raw.JSON(t, &res)
	if res.OK || !strings.Contains(res.Message, "upstream rejected credential [REDACTED] retry later") || bytes.Contains(raw.Body, []byte(hookSecret)) {
		t.Fatalf("failed test %s", raw.Body)
	}
	if st, lastErr, _ := h.status(hook.ID); st != "error" || strings.Contains(lastErr, hookSecret) || !strings.Contains(lastErr, "[REDACTED]") {
		t.Fatalf("status %s %q", st, lastErr)
	}
	// Sync is refused for types that do not sync.
	if r := a.Do(http.MethodPost, "/api/v1/integrations/"+hook.ID+"/sync", nil); r.Status != 409 {
		t.Fatalf("sync of a webhook type: %d", r.Status)
	}
	// A disabled integration can be tested; its status stays "disabled".
	a.Do(http.MethodPatch, "/api/v1/integrations/"+hook.ID, map[string]any{"enabled": false}).Expect(t, 200)
	h.fake.setFail(false)
	a.Do(http.MethodPost, "/api/v1/integrations/"+hook.ID+"/test", nil).Expect(t, 200).JSON(t, &res)
	if st, _, _ := h.status(hook.ID); !res.OK || st != "disabled" {
		t.Fatalf("disabled test: %v %s", res, st)
	}

	// A syncing type's test does not touch the status.
	fake := h.create(fakeSyncBody("Fake"))
	h.fake.setFail(true)
	a.Do(http.MethodPost, "/api/v1/integrations/"+fake.ID+"/test", nil).Expect(t, 200).JSON(t, &res)
	if st, _, _ := h.status(fake.ID); res.OK || st != "pending" {
		t.Fatalf("sync type test: %v %s", res, st)
	}

	// Proxmox: an unreachable API fails cleanly, without the secret.
	body := proxmoxBody("PVE")
	body["config"].(map[string]any)["base_url"] = "https://127.0.0.1:1"
	pve := h.create(body)
	raw = a.Do(http.MethodPost, "/api/v1/integrations/"+pve.ID+"/test", nil).Expect(t, 200)
	raw.JSON(t, &res)
	if res.OK || res.Message == "" || bytes.Contains(raw.Body, []byte(pveSecret)) {
		t.Fatalf("proxmox test %s", raw.Body)
	}
	a.Do(http.MethodPost, "/api/v1/integrations/0b9c7a1e-8d7c-4b41-9a51-3f4b8f6f7a10/test", nil).Expect(t, 404)

	if n := authtest.CountAudit(t, h.pool, "integration.test", true); n != 2 {
		t.Errorf("successful test audits: %d", n)
	}
	if n := authtest.CountAudit(t, h.pool, "integration.test", false); n != 3 {
		t.Errorf("failed test audits: %d", n)
	}
}

func TestSyncEndpointRecordsStatus(t *testing.T) {
	h := newHarness(t, false)
	a := h.admin
	it := h.create(fakeSyncBody("Fake"))

	var res apitypes.OKMessage
	a.Do(http.MethodPost, "/api/v1/integrations/"+it.ID+"/sync", nil).Expect(t, 200).JSON(t, &res)
	if !res.OK || res.Message != "synced" {
		t.Fatalf("sync %+v", res)
	}
	var got integrations.Integration
	a.Do(http.MethodGet, "/api/v1/integrations/"+it.ID, nil).Expect(t, 200).JSON(t, &got)
	if got.Status != "ok" || got.LastSyncAt == nil || got.LastError != "" {
		t.Fatalf("after sync %+v", got)
	}
	firstSync := *got.LastSyncAt

	h.fake.setFail(true)
	raw := a.Do(http.MethodPost, "/api/v1/integrations/"+it.ID+"/sync", nil).Expect(t, 200)
	raw.JSON(t, &res)
	if res.OK || bytes.Contains(raw.Body, []byte(fakeAPIKey)) || !strings.Contains(res.Message, "[REDACTED]") {
		t.Fatalf("failed sync %s", raw.Body)
	}
	a.Do(http.MethodGet, "/api/v1/integrations/"+it.ID, nil).Expect(t, 200).JSON(t, &got)
	if got.Status != "error" || got.LastSyncAt == nil || !got.LastSyncAt.Equal(firstSync) || strings.Contains(got.LastError, fakeAPIKey) {
		t.Fatalf("after failed sync %+v", got)
	}

	a.Do(http.MethodPatch, "/api/v1/integrations/"+it.ID, map[string]any{"enabled": false}).Expect(t, 200)
	if r := a.Do(http.MethodPost, "/api/v1/integrations/"+it.ID+"/sync", nil); r.Status != 409 {
		t.Fatalf("sync of a disabled integration: %d", r.Status)
	}
	if authtest.CountAudit(t, h.pool, "integration.sync", true) != 1 || authtest.CountAudit(t, h.pool, "integration.sync", false) != 1 {
		t.Fatal("sync audit entries")
	}
}

func TestSecretBlobBoundToRow(t *testing.T) {
	h := newHarness(t, false)
	a := h.admin
	src := h.create(fakeSyncBody("Source"))
	dst := h.create(fakeSyncBody("Target"))
	// Simulate an attacker with database write access copying credentials
	// from one integration to another.
	h.exec(`UPDATE integrations SET secret_enc = (SELECT secret_enc FROM integrations WHERE id = $1) WHERE id = $2`, src.ID, dst.ID)

	var got integrations.Integration
	a.Do(http.MethodGet, "/api/v1/integrations/"+dst.ID, nil).Expect(t, 200).JSON(t, &got)
	if len(got.SecretFieldsSet) != 0 {
		t.Fatalf("copied blob decrypted: %v", got.SecretFieldsSet)
	}
	var res apitypes.OKMessage
	a.Do(http.MethodPost, "/api/v1/integrations/"+dst.ID+"/sync", nil).Expect(t, 200).JSON(t, &res)
	if res.OK || !strings.Contains(res.Message, "cannot be decrypted") || h.fake.syncCalls.Load() != 0 {
		t.Fatalf("sync with a foreign blob: %+v (runner calls %d)", res, h.fake.syncCalls.Load())
	}
	if st, _, _ := h.status(dst.ID); st != "error" {
		t.Fatalf("status %s", st)
	}
	// The row stays editable without re-entering secrets...
	a.Do(http.MethodPatch, "/api/v1/integrations/"+dst.ID, map[string]any{"name": "Target 2",
		"config": map[string]any{"endpoint": "https://api.example.com", "mode": "b"}}).Expect(t, 200)
	// ...except for its destination: the blob could become readable again
	// (previous server key restored) and must not follow a retarget.
	r := a.Do(http.MethodPatch, "/api/v1/integrations/"+dst.ID, map[string]any{"config": map[string]any{"endpoint": "https://b.example"}})
	if r.Status != 422 || !bytes.Contains(r.Body, []byte("secrets.api_key")) {
		t.Fatalf("retarget with unreadable secrets: %d %s", r.Status, r.Body)
	}
	// ...and providing the secrets again repairs it.
	a.Do(http.MethodPatch, "/api/v1/integrations/"+dst.ID, map[string]any{"secrets": map[string]any{"api_key": "repaired-key"}}).
		Expect(t, 200).JSON(t, &got)
	if len(got.SecretFieldsSet) != 1 {
		t.Fatalf("repair %+v", got)
	}
	a.Do(http.MethodPost, "/api/v1/integrations/"+dst.ID+"/sync", nil).Expect(t, 200).JSON(t, &res)
	if !res.OK {
		t.Fatalf("sync after repair %+v", res)
	}
}

// TestSchedulerAndManualSyncShareOneRun checks that the scheduler syncs new
// integrations on its own and that a manual sync joins a running scheduled
// sync instead of starting a second one.
func TestSchedulerAndManualSyncShareOneRun(t *testing.T) {
	h := newHarness(t, true)
	gate := make(chan struct{})
	h.fake.setGate(gate)
	it := h.create(fakeSyncBody("Scheduled"))
	// Types that do not sync are never scheduled.
	h.create(map[string]any{"type": "ddos_fakehook", "name": "Hook", "secrets": map[string]any{"signing_secret": "whsec-0123456789"}})

	waitUntil(t, "the scheduled sync", func() bool { return h.fake.syncCalls.Load() == 1 })
	var (
		res  apitypes.OKMessage
		wg   sync.WaitGroup
		code int
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		r := h.admin.Do(http.MethodPost, "/api/v1/integrations/"+it.ID+"/sync", nil)
		code = r.Status
		r.JSON(t, &res)
	}()
	waitUntil(t, "the manual sync to join", func() bool { return h.mod.SyncWaiters(it.ID) == 1 })
	close(gate)
	wg.Wait()
	if code != 200 || !res.OK || res.Message != "synced" {
		t.Fatalf("manual sync: %d %+v", code, res)
	}
	if n := h.fake.syncCalls.Load(); n != 1 {
		t.Fatalf("runner called %d times, want 1", n)
	}
	waitUntil(t, "the recorded status", func() bool { st, _, synced := h.status(it.ID); return st == "ok" && synced })
	var joined bool
	h.scalar(&joined, `SELECT (metadata->>'joined_running_sync')::boolean FROM audit_logs WHERE action = 'integration.sync'`)
	if !joined {
		t.Fatal("audit must record that the manual sync joined the running one")
	}
}

// TestStaleRunResultDiscarded: a run that loaded settings since edited must
// not overwrite the status implied by the edit.
func TestStaleRunResultDiscarded(t *testing.T) {
	h := newHarness(t, false)
	it := h.create(fakeSyncBody("Fake"))
	gate := make(chan struct{})
	h.fake.setGate(gate)
	h.fake.setFail(true)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		h.admin.Do(http.MethodPost, "/api/v1/integrations/"+it.ID+"/sync", nil)
	}()
	waitUntil(t, "the sync to start", func() bool { return h.fake.syncCalls.Load() == 1 })
	h.admin.Do(http.MethodPatch, "/api/v1/integrations/"+it.ID, map[string]any{"secrets": map[string]any{"api_key": "new-key-0123"}}).Expect(t, 200)
	close(gate)
	wg.Wait()
	h.mod.WaitIdle()
	if st, lastErr, _ := h.status(it.ID); st != "pending" || lastErr != "" {
		t.Fatalf("stale failure recorded: %s %q", st, lastErr)
	}
}
