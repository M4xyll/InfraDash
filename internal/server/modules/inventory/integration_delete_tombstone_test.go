package inventory

import (
	"net/http"
	"testing"
)

// Deleting a discovered container or guest from the inventory UI records a
// tombstone, so discovery never re-creates it from a later report; servers
// and manual assets are never tombstoned.
func TestDeleteAssetRecordsDiscoveryTombstone(t *testing.T) {
	h := newHarness(t)
	host := h.createAsset(map[string]any{"kind": "server", "name": "host"})
	var ctr, vm string
	h.scalar(&ctr, `INSERT INTO assets (kind, subtype, parent_id, name, source, external_ref)
		VALUES ('container', 'docker', $1, 'nginx', 'agent', $2) RETURNING id`, host.ID, "agent:"+host.ID+":docker:abc")
	h.scalar(&vm, `INSERT INTO assets (kind, subtype, parent_id, name, source, external_ref)
		VALUES ('vm', 'vm', $1, 'web', 'proxmox', $2) RETURNING id`, host.ID, "pve:guest:lab/qemu/101")

	h.admin.Do(http.MethodDelete, "/api/v1/assets/"+ctr, nil).Expect(t, http.StatusNoContent)
	h.admin.Do(http.MethodDelete, "/api/v1/assets/"+vm, nil).Expect(t, http.StatusNoContent)

	var kind, name string
	h.scalar(&kind, `SELECT kind FROM deleted_discovered_assets WHERE external_ref = $1`, "agent:"+host.ID+":docker:abc")
	h.scalar(&name, `SELECT name FROM deleted_discovered_assets WHERE external_ref = $1`, "pve:guest:lab/qemu/101")
	if kind != "container" {
		t.Errorf("container tombstone kind = %q", kind)
	}
	if name != "web" {
		t.Errorf("guest tombstone name = %q", name)
	}
}

// Deleting a server must not tombstone its reference: when the agent
// re-enrolls or the Proxmox integration re-adds the node, it must come back.
func TestDeleteServerDoesNotTombstone(t *testing.T) {
	h := newHarness(t)
	var node string
	h.scalar(&node, `INSERT INTO assets (kind, name, source, external_ref)
		VALUES ('server', 'pve1', 'agent', $1) RETURNING id`, "pve:node:lab/pve1")

	h.admin.Do(http.MethodDelete, "/api/v1/assets/"+node, nil).Expect(t, http.StatusNoContent)

	var n int
	h.scalar(&n, `SELECT count(*) FROM deleted_discovered_assets`)
	if n != 0 {
		t.Fatalf("server tombstoned (%d rows)", n)
	}
}
