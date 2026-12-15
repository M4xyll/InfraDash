package inventory

import (
	"net/http"
	"testing"
	"time"
)

// Deleting a server that an agent-measured backup target reads its capacity
// from used to fail (422: backup_targets_agent_needs_asset violated by the
// ON DELETE SET NULL). The target now becomes manually sized, keeping its
// last measured capacity, whether the server is deleted directly or with
// its parent.
func TestDeleteAssetBackingAgentMeasuredBackupTarget(t *testing.T) {
	h := newHarness(t)
	pbs := h.createAsset(map[string]any{"kind": "server", "name": "pbs-par-01"})
	host := h.createAsset(map[string]any{"kind": "server", "name": "host"})
	nas := h.createAsset(map[string]any{"kind": "vm", "name": "nas-vm", "parent_id": host.ID})
	measured := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	var direct, cascaded, manual string
	h.scalar(&direct, `INSERT INTO backup_targets (name, type, asset_id, capacity_source, mountpoint, total_bytes, used_bytes, capacity_updated_at)
		VALUES ('pbs', 'pbs', $1, 'agent', '/mnt/datastore', 4000, 1000, $2) RETURNING id`, pbs.ID, measured)
	h.scalar(&cascaded, `INSERT INTO backup_targets (name, type, asset_id, capacity_source, mountpoint, total_bytes, used_bytes)
		VALUES ('nas', 'nfs', $1, 'agent', '/srv/backup', 900, 100) RETURNING id`, nas.ID)
	h.scalar(&manual, `INSERT INTO backup_targets (name, type, asset_id, capacity_source, total_bytes)
		VALUES ('typed', 'server', $1, 'manual', 5) RETURNING id`, pbs.ID)

	h.admin.Do(http.MethodDelete, "/api/v1/assets/"+pbs.ID, nil).Expect(t, http.StatusNoContent)
	h.admin.Do(http.MethodDelete, "/api/v1/assets/"+host.ID, nil).Expect(t, http.StatusNoContent)

	check := func(id string, total, used int64, mountpoint string) {
		t.Helper()
		var source, mp string
		var gotTotal, gotUsed int64
		var linked bool
		h.scalar(&source, `SELECT capacity_source FROM backup_targets WHERE id = $1`, id)
		h.scalar(&linked, `SELECT asset_id IS NOT NULL FROM backup_targets WHERE id = $1`, id)
		h.scalar(&gotTotal, `SELECT total_bytes FROM backup_targets WHERE id = $1`, id)
		h.scalar(&gotUsed, `SELECT used_bytes FROM backup_targets WHERE id = $1`, id)
		h.scalar(&mp, `SELECT mountpoint FROM backup_targets WHERE id = $1`, id)
		if source != "manual" || linked || gotTotal != total || gotUsed != used || mp != mountpoint {
			t.Errorf("target %s = %s linked=%v %d/%d %q", id, source, linked, gotUsed, gotTotal, mp)
		}
	}
	check(direct, 4000, 1000, "/mnt/datastore")
	check(cascaded, 900, 100, "/srv/backup")
	check(manual, 5, 0, "")
	var at time.Time
	h.scalar(&at, `SELECT capacity_updated_at FROM backup_targets WHERE id = $1`, direct)
	if !at.Equal(measured) {
		t.Errorf("last measurement time = %v, want %v", at, measured)
	}
}
