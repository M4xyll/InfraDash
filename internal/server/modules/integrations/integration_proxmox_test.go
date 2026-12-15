package integrations_test

import (
	"crypto/sha256"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/infradash/infradash/internal/server/apitypes"
	"github.com/infradash/infradash/pkg/proxmox"
)

// fakePVE serves a standalone Proxmox node "pve" with one VM.
func fakePVE(t *testing.T, tokenSecret string) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	routes := map[string]string{
		"/version":        `{"data":{"release":"8.3","repoid":"3e76eec2","version":"8.3.2"}}`,
		"/cluster/status": `{"data":[{"id":"node/pve","ip":"192.168.1.10","local":1,"name":"pve","nodeid":0,"online":1,"type":"node"}]}`,
		"/nodes": `{"data":[{"cpu":0.02,"id":"node/pve","maxcpu":8,"maxmem":34359738368,"mem":12884901888,` +
			`"node":"pve","status":"online","type":"node","uptime":345600}]}`,
		"/cluster/resources": `{"data":[{"cpu":0.5,"diskread":1000,"diskwrite":2000,"id":"qemu/100","maxcpu":2,` +
			`"maxdisk":21474836480,"maxmem":2147483648,"mem":1073741824,"name":"nas-vm","netin":3000,"netout":4000,` +
			`"node":"pve","status":"running","template":0,"type":"qemu","uptime":600,"vmid":100}]}`,
		"/nodes/pve/storage": `{"data":[` +
			`{"active":1,"avail":51539607552,"content":"iso,vztmpl,backup","enabled":1,"shared":0,"storage":"local","total":68719476736,"type":"dir","used":17179869184},` +
			`{"active":1,"avail":858993459200,"content":"images,rootdir","enabled":1,"shared":0,"storage":"local-zfs","total":966367641600,"type":"zfspool","used":107374182400}]}`,
		"/nodes/pve/qemu/100/config": `{"data":{"cores":2,"memory":"2048","name":"nas-vm","net0":"virtio=BC:24:11:AB:CD:EF,bridge=vmbr0",` +
			`"ostype":"l26","scsi0":"local-zfs:vm-100-disk-0,size=20G","sockets":1}}`,
	}
	var hits atomic.Int64
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("Authorization") != "PVEAPIToken=infradash@pve!dashboard="+tokenSecret {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, ok := routes[strings.TrimPrefix(r.URL.Path, "/api2/json")]
		if !ok {
			// e.g. the QEMU guest agent: not running.
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}))
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv, &hits
}

// TestProxmoxSyncEndToEnd runs the agentless sync against a fake API through
// the real discovery reconciler.
func TestProxmoxSyncEndToEnd(t *testing.T) {
	h := newHarness(t, false)
	srv, hits := fakePVE(t, pveSecret)
	sum := sha256.Sum256(srv.Certificate().Raw)
	body := proxmoxBody("PVE")
	cfg := body["config"].(map[string]any)
	cfg["base_url"], cfg["verify_tls"], cfg["tls_fingerprint_sha256"] = srv.URL, false, proxmox.FormatFingerprint(sum[:])
	it := h.create(body)

	var res apitypes.OKMessage
	h.admin.Do(http.MethodPost, "/api/v1/integrations/"+it.ID+"/test", nil).Expect(t, 200).JSON(t, &res)
	if !res.OK || !strings.Contains(res.Message, "standalone") {
		t.Fatalf("test %+v", res)
	}
	for i := 0; i < 2; i++ { // the second sync must be idempotent
		h.admin.Do(http.MethodPost, "/api/v1/integrations/"+it.ID+"/sync", nil).Expect(t, 200).JSON(t, &res)
		if !res.OK || !strings.HasPrefix(res.Message, "Synchronised 1 node(s), 1 guest(s), 2 storage(s)") {
			t.Fatalf("sync %d: %+v", i, res)
		}
	}
	if st, lastErr, synced := h.status(it.ID); st != "ok" || lastErr != "" || !synced {
		t.Fatalf("status %s %q %v", st, lastErr, synced)
	}

	var nodeID, nodeSource, hypervisor string
	h.scalar(&nodeID, `SELECT id::text FROM assets WHERE external_ref = 'pve:standalone-pve:node:pve'`)
	h.scalar(&nodeSource, `SELECT source FROM assets WHERE id = $1`, nodeID)
	h.scalar(&hypervisor, `SELECT coalesce(hypervisor, '') FROM assets WHERE id = $1`, nodeID)
	if nodeSource != "proxmox" || hypervisor != "proxmox" {
		t.Fatalf("node asset source=%s hypervisor=%s", nodeSource, hypervisor)
	}
	var vms, pools int
	h.scalar(&vms, `SELECT count(*) FROM assets WHERE external_ref = 'pve:standalone-pve:qemu:100' AND parent_id = $1 AND kind = 'vm'`, nodeID)
	h.scalar(&pools, `SELECT count(*) FROM storage_pools WHERE source = 'proxmox' AND asset_id = $1`, nodeID)
	if vms != 1 || pools != 2 {
		t.Fatalf("vms=%d pools=%d", vms, pools)
	}
	var assets int
	h.scalar(&assets, `SELECT count(*) FROM assets`)
	if assets != 2 {
		t.Fatalf("%d assets after two syncs, want 2", assets)
	}
	// Host facts come from the node listing (no agent on the node)...
	var memory int64
	h.scalar(&memory, `SELECT coalesce(memory_bytes, 0) FROM assets WHERE id = $1`, nodeID)
	if memory != 34359738368 {
		t.Fatalf("node memory_bytes %d", memory)
	}
	// ...and live guest metrics are recorded for the VM.
	var samples int
	var state string
	h.scalar(&samples, `SELECT count(*) FROM metric_samples s JOIN assets a ON a.id = s.asset_id
		WHERE a.external_ref = 'pve:standalone-pve:qemu:100' AND s.cpu_pct = 50`)
	h.scalar(&state, `SELECT discovered_state FROM assets WHERE external_ref = 'pve:standalone-pve:qemu:100'`)
	if samples == 0 || state != "running" {
		t.Fatalf("live metrics: %d samples, state %q", samples, state)
	}
	if hits.Load() == 0 {
		t.Fatal("fake API not called")
	}
	if n := h.fake.syncCalls.Load(); n != 0 {
		t.Fatalf("fake runner called %d times", n)
	}
}
