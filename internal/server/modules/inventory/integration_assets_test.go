package inventory

import (
	"context"
	"net/http"
	"testing"

	"github.com/M4xyll/InfraDash/internal/server/auth/authtest"
	"github.com/M4xyll/InfraDash/internal/server/events"
)

func TestAssetPlacementRules(t *testing.T) {
	h := newHarness(t)
	c := h.admin
	srv := h.createAsset(map[string]any{"kind": "server", "name": "srv", "subtype": "dedicated"})
	vm := h.createAsset(map[string]any{"kind": "vm", "name": "vm", "subtype": "lxc", "parent_id": srv.ID})
	ct := h.createAsset(map[string]any{"kind": "container", "name": "ct", "parent_id": vm.ID})
	h.createAsset(map[string]any{"kind": "container", "name": "ct-on-host", "parent_id": srv.ID})

	bad := []struct {
		name  string
		body  map[string]any
		field string
	}{
		{"server with parent", map[string]any{"kind": "server", "name": "x", "parent_id": srv.ID}, "parent_id"},
		{"vm under vm", map[string]any{"kind": "vm", "name": "x", "parent_id": vm.ID}, "parent_id"},
		{"container under container", map[string]any{"kind": "container", "name": "x", "parent_id": ct.ID}, "parent_id"},
		{"unknown parent", map[string]any{"kind": "vm", "name": "x", "parent_id": "00000000-0000-4000-8000-000000000001"}, "parent_id"},
		{"unknown location", map[string]any{"kind": "server", "name": "x", "location_id": "00000000-0000-4000-8000-000000000001"}, "location_id"},
		{"bad subtype", map[string]any{"kind": "vm", "name": "x", "subtype": "nas", "parent_id": srv.ID}, "subtype"},
		{"missing name", map[string]any{"kind": "server"}, "name"},
		{"bad kind", map[string]any{"kind": "router", "name": "x"}, "kind"},
		{"bad url", map[string]any{"kind": "server", "name": "x", "management_url": "file:///etc/passwd"}, "management_url"},
		{"bad tags", map[string]any{"kind": "server", "name": "x", "tags": []string{"no spaces"}}, "tags"},
	}
	for _, b := range bad {
		r := c.Do(http.MethodPost, "/api/v1/assets", b.body).Expect(t, http.StatusUnprocessableEntity)
		if fieldError(t, r, b.field) == "" {
			t.Errorf("%s: no error on %s: %s", b.name, b.field, r.Body)
		}
	}

	// kind is immutable; self-parenting and moving a VM under a VM refused.
	if fieldError(t, h.patchAsset(vm.ID, map[string]any{"kind": "server"}, 422), "kind") == "" {
		t.Fatal("kind change accepted")
	}
	h.patchAsset(vm.ID, map[string]any{"kind": "vm", "name": "vm"}, http.StatusOK)
	if fieldError(t, h.patchAsset(vm.ID, map[string]any{"parent_id": vm.ID}, 422), "parent_id") == "" {
		t.Fatal("self parent accepted")
	}
	vm2 := h.createAsset(map[string]any{"kind": "vm", "name": "vm2", "parent_id": srv.ID})
	h.patchAsset(vm.ID, map[string]any{"parent_id": vm2.ID}, http.StatusUnprocessableEntity)
	// A standalone VM (external VPS) has no parent and owns its location;
	// clearing the parent of a hosted VM turns it into one.
	var loc string
	h.scalar(&loc, `INSERT INTO locations (name) VALUES ('External') RETURNING id`)
	vps := h.createAsset(map[string]any{"kind": "vm", "name": "vps", "subtype": "vm", "location_id": loc})
	if vps.Parent != nil {
		t.Fatal("standalone vm has a parent")
	}
	h.patchAsset(vm.ID, map[string]any{"parent_id": nil}, http.StatusOK)
	h.patchAsset(srv.ID, map[string]any{"parent_id": vm.ID}, http.StatusUnprocessableEntity)
	// A container may move from a VM to a server.
	h.patchAsset(ct.ID, map[string]any{"parent_id": srv.ID}, http.StatusOK)

	if authtest.CountAudit(t, h.pool, "asset.create", true) != 6 {
		t.Fatal("asset.create not audited")
	}
}

func TestCycleDetection(t *testing.T) {
	h := newHarness(t)
	srv := h.createAsset(map[string]any{"kind": "server", "name": "srv"})
	vm := h.createAsset(map[string]any{"kind": "vm", "name": "vm", "parent_id": srv.ID})
	ct := h.createAsset(map[string]any{"kind": "container", "name": "ct", "parent_id": vm.ID})
	ctx := context.Background()

	cases := []struct {
		asset, candidate string
		cycle            bool
	}{
		{srv.ID, srv.ID, true}, // self
		{srv.ID, vm.ID, true},  // under its child
		{srv.ID, ct.ID, true},  // under its grandchild
		{vm.ID, ct.ID, true},
		{ct.ID, srv.ID, false},
		{vm.ID, srv.ID, false},
	}
	for _, c := range cases {
		got, err := isSelfOrAncestor(ctx, h.pool, c.asset, c.candidate)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.cycle {
			t.Errorf("isSelfOrAncestor(%s under %s) = %v, want %v", c.asset, c.candidate, got, c.cycle)
		}
	}
	keys, err := subtreeKeys(ctx, h.pool, srv.ID)
	if err != nil || len(keys) != 2 || keys[0].ID != vm.ID || keys[1].ID != ct.ID {
		t.Fatalf("subtree = %+v, %v", keys, err)
	}
	if d := h.getAsset(ct.ID); len(d.Ancestors) != 2 || d.Ancestors[0].ID != srv.ID || d.Ancestors[1].ID != vm.ID {
		t.Fatalf("ancestors = %+v", d.Ancestors)
	}
}

func TestLocationPropagation(t *testing.T) {
	h := newHarness(t)
	paris, lyon := h.createLocation("Paris"), h.createLocation("Lyon")
	srvA := h.createAsset(map[string]any{"kind": "server", "name": "a", "location_id": paris.ID})
	srvB := h.createAsset(map[string]any{"kind": "server", "name": "b", "location_id": lyon.ID})

	// Children inherit the root server's location; a conflicting one is refused.
	vm := h.createAsset(map[string]any{"kind": "vm", "name": "vm", "parent_id": srvA.ID})
	ct := h.createAsset(map[string]any{"kind": "container", "name": "ct", "parent_id": vm.ID, "location_id": paris.ID})
	if vm.LocationID == nil || *vm.LocationID != paris.ID || ct.LocationID == nil || *ct.LocationID != paris.ID {
		t.Fatalf("children not located in Paris: vm=%v ct=%v", vm.LocationID, ct.LocationID)
	}
	if vm.Location == nil || vm.Location.Name != "Paris" {
		t.Fatalf("location ref = %+v", vm.Location)
	}
	r := h.admin.Do(http.MethodPost, "/api/v1/assets",
		map[string]any{"kind": "vm", "name": "x", "parent_id": srvA.ID, "location_id": lyon.ID}).
		Expect(t, http.StatusUnprocessableEntity)
	if fieldError(t, r, "location_id") == "" {
		t.Fatal("conflicting child location accepted")
	}
	h.patchAsset(vm.ID, map[string]any{"location_id": lyon.ID}, http.StatusUnprocessableEntity)

	locOf := func(id string) string {
		var loc *string
		h.scalar(&loc, `SELECT location_id::text FROM assets WHERE id = $1`, id)
		if loc == nil {
			return ""
		}
		return *loc
	}

	// Moving the server moves its whole subtree, in one transaction.
	h.drainEvents()
	h.patchAsset(srvA.ID, map[string]any{"location_id": lyon.ID}, http.StatusOK)
	if locOf(vm.ID) != lyon.ID || locOf(ct.ID) != lyon.ID {
		t.Fatal("location not propagated to descendants")
	}
	if n := len(h.drainEvents()); n != 3 {
		t.Fatalf("expected 3 asset.updated events, got %d", n)
	}

	// Clearing the server's location clears the subtree too.
	h.patchAsset(srvA.ID, map[string]any{"location_id": nil}, http.StatusOK)
	if locOf(vm.ID) != "" || locOf(ct.ID) != "" {
		t.Fatal("location clear not propagated")
	}

	// Re-parenting a VM to a server elsewhere moves it with its containers.
	h.patchAsset(srvA.ID, map[string]any{"location_id": paris.ID}, http.StatusOK)
	h.patchAsset(vm.ID, map[string]any{"parent_id": srvB.ID}, http.StatusOK)
	if locOf(vm.ID) != lyon.ID || locOf(ct.ID) != lyon.ID {
		t.Fatalf("re-parent did not move location: vm=%s ct=%s", locOf(vm.ID), locOf(ct.ID))
	}
	d := h.getAsset(vm.ID)
	if d.Parent == nil || d.Parent.ID != srvB.ID || d.Parent.Kind != "server" || d.Parent.Name != "b" {
		t.Fatalf("parent ref = %+v", d.Parent)
	}
	var counts [2]int
	h.scalar(&counts[0], `SELECT count(*) FROM assets WHERE parent_id = $1`, srvA.ID)
	h.scalar(&counts[1], `SELECT count(*) FROM assets WHERE parent_id = $1`, srvB.ID)
	if a := h.getAsset(srvA.ID); a.ChildrenCount != counts[0] || a.ChildrenCount != 0 {
		t.Fatalf("children_count of a = %d", a.ChildrenCount)
	}
	if b := h.getAsset(srvB.ID); b.ChildrenCount != 1 || len(b.Children) != 1 || b.Children[0].ID != vm.ID {
		t.Fatalf("children of b = %+v", b.Children)
	}
	// The same location as inherited is accepted (forms echo it back).
	h.patchAsset(vm.ID, map[string]any{"location_id": lyon.ID, "name": "vm-renamed"}, http.StatusOK)
}

func TestDiscoveredAssetRules(t *testing.T) {
	h := newHarness(t)
	srv := h.createAsset(map[string]any{"kind": "server", "name": "pve1"})
	other := h.createAsset(map[string]any{"kind": "server", "name": "pve2"})
	var guestID string
	h.scalar(&guestID, `INSERT INTO assets (kind, subtype, parent_id, name, os, cpu_cores, source, external_ref, discovered_state)
		VALUES ('vm', 'vm', $1, 'guest-100', 'debian 12', 2, 'proxmox', 'pve:standalone-pve1:qemu:100', 'running')
		RETURNING id`, srv.ID)

	for field, val := range map[string]any{"os": "ubuntu", "cpu_cores": 8, "memory_bytes": 1, "disk_bytes": 1,
		"cpu_model": "x", "hypervisor": "kvm", "image": "x", "parent_id": other.ID, "subtype": "lxc"} {
		r := h.patchAsset(guestID, map[string]any{field: val}, http.StatusUnprocessableEntity)
		if msg := fieldError(t, r, field); msg != msgDiscoveryOwned {
			t.Errorf("%s: message %q", field, msg)
		}
	}
	// Repeating the current value is not an edit.
	h.patchAsset(guestID, map[string]any{"os": "debian 12", "cpu_cores": 2}, http.StatusOK)
	// Unknown fields (source, external_ref...) are rejected by the decoder.
	h.patchAsset(guestID, map[string]any{"source": "manual"}, http.StatusUnprocessableEntity)

	// User fields stay editable.
	var d AssetDetail
	h.patchAsset(guestID, map[string]any{"name": "web", "description": "front", "tags": []string{"prod"},
		"attributes": map[string]string{"owner": "ops"}, "maintenance": true, "management_url": "https://pve1:8006/",
		"monthly_cost_cents": 500, "currency": "eur", "bandwidth_capacity_mbps": 1000}, http.StatusOK).JSON(t, &d)
	if d.Name != "web" || d.Currency != "EUR" || !d.Maintenance || d.Source != "proxmox" || d.OS != "debian 12" {
		t.Fatalf("patched guest = %+v", d.Asset)
	}

	// Hostname may be filled while empty, then belongs to discovery.
	h.patchAsset(guestID, map[string]any{"hostname": "web.lan"}, http.StatusOK)
	if msg := fieldError(t, h.patchAsset(guestID, map[string]any{"hostname": "other.lan"}, 422), "hostname"); msg != msgDiscoveryOwned {
		t.Fatalf("hostname message %q", msg)
	}
	// Two effective edits (user fields, hostname); no-ops and refusals are not audited.
	if authtest.CountAudit(t, h.pool, "asset.update", true) != 2 {
		t.Fatalf("asset.update audits = %d", authtest.CountAudit(t, h.pool, "asset.update", true))
	}
}

func TestDeleteCascade(t *testing.T) {
	h := newHarness(t)
	srv := h.createAsset(map[string]any{"kind": "server", "name": "srv"})
	vm := h.createAsset(map[string]any{"kind": "vm", "name": "vm", "parent_id": srv.ID})
	ct := h.createAsset(map[string]any{"kind": "container", "name": "ct", "parent_id": vm.ID})
	keep := h.createAsset(map[string]any{"kind": "server", "name": "keep"})
	h.exec(`INSERT INTO ip_addresses (address, status, asset_id) VALUES ('192.0.2.5', 'assigned', $1),
		('192.0.2.6', 'reserved', $1)`, vm.ID)
	for _, id := range []string{srv.ID, vm.ID, ct.ID, keep.ID} {
		h.deps.Live.Set(events.LiveMetrics{AssetID: id, TS: nowUTC()})
	}

	h.drainEvents()
	h.admin.Do(http.MethodDelete, "/api/v1/assets/"+srv.ID, nil).Expect(t, http.StatusNoContent)
	h.admin.Do(http.MethodDelete, "/api/v1/assets/"+srv.ID, nil).Expect(t, http.StatusNotFound)

	var n int
	h.scalar(&n, `SELECT count(*) FROM assets`)
	if n != 1 {
		t.Fatalf("assets left = %d", n)
	}
	h.scalar(&n, `SELECT count(*) FROM ip_addresses WHERE asset_id IS NULL`)
	if n != 1 {
		t.Fatalf("reserved IP should survive unlinked, assigned one released (unlinked rows = %d)", n)
	}
	for _, id := range []string{srv.ID, vm.ID, ct.ID} {
		if _, ok := h.deps.Live.Get(id); ok {
			t.Errorf("live sample of %s kept", id)
		}
	}
	if _, ok := h.deps.Live.Get(keep.ID); !ok {
		t.Error("live sample of an unrelated asset dropped")
	}
	evs := h.drainEvents()
	if len(evs) != 3 {
		t.Fatalf("events = %+v", evs)
	}
	order := []string{ct.ID, vm.ID, srv.ID}
	for i, e := range evs {
		d, ok := e.Data.(events.InventoryChangedData)
		if e.Type != events.AssetDeleted || !ok || d.AssetID != order[i] {
			t.Fatalf("event %d = %+v", i, e)
		}
	}
	if authtest.CountAudit(t, h.pool, "asset.delete", true) != 1 {
		t.Fatal("asset.delete not audited")
	}

	// Deleting a child announces its parent's children_count change.
	vm2 := h.createAsset(map[string]any{"kind": "vm", "name": "vm2", "parent_id": keep.ID})
	h.drainEvents()
	h.admin.Do(http.MethodDelete, "/api/v1/assets/"+vm2.ID, nil).Expect(t, http.StatusNoContent)
	evs = h.drainEvents()
	if len(evs) != 2 || evs[1].Type != events.AssetUpdated || evs[1].Data.(events.InventoryChangedData).AssetID != keep.ID {
		t.Fatalf("events = %+v", evs)
	}
}
