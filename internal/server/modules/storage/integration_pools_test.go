package storage_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/modules/storage"
)

var poolKeys = []string{"id", "asset", "location", "name", "type", "total_bytes", "used_bytes", "free_bytes",
	"allocated_bytes", "usage_pct", "overcommit_pct", "shared", "content", "enabled", "source", "external_ref",
	"notes", "allocation_count", "created_at", "updated_at"}

func TestPoolsCRUD(t *testing.T) {
	h := newHarness(t)
	a := h.admin
	paris := h.insertLocation("Paris")
	srv := h.insertServer("pve1", &paris)

	// Validation.
	res := a.Do(http.MethodPost, "/api/v1/storage/pools", map[string]any{"name": "x", "type": "floppy"}).Expect(t, 422)
	if d := errorDetails(t, res); d["type"] == "" || d["total_bytes"] != "is required" {
		t.Fatalf("details %v", d)
	}
	res = a.Do(http.MethodPost, "/api/v1/storage/pools", map[string]any{
		"name": "x", "type": "zfs", "total_bytes": 10, "used_bytes": 11}).Expect(t, 422)
	if d := errorDetails(t, res); d["used_bytes"] == "" {
		t.Fatalf("used > total: %v", d)
	}
	res = a.Do(http.MethodPost, "/api/v1/storage/pools", map[string]any{
		"name": "x", "type": "zfs", "total_bytes": 10, "asset_id": "6f1c2a0e-1111-4222-8333-444455556666"}).Expect(t, 422)
	if d := errorDetails(t, res); d["asset_id"] != "does not exist" {
		t.Fatalf("dangling asset: %v", d)
	}

	// Create: the pool inherits its server's location.
	res = a.Do(http.MethodPost, "/api/v1/storage/pools", map[string]any{
		"name": "local-zfs", "type": "zfs", "asset_id": srv, "total_bytes": 100 * gib, "used_bytes": 25 * gib,
		"content": []string{"images", "rootdir"}}).Expect(t, 201)
	assertExactKeys(t, "StoragePool", res.Body, poolKeys...)
	if v := rawField(t, res.Body, "external_ref"); v != "null" {
		t.Fatalf("external_ref = %s", v)
	}
	var p storage.Pool
	res.JSON(t, &p)
	if p.Source != "manual" || !p.Enabled || p.Shared || p.FreeBytes != 75*gib || p.UsagePct != 25 ||
		p.Asset == nil || p.Asset.ID != srv || p.Asset.Kind != "server" || p.Asset.Status != "up" ||
		p.Location == nil || p.Location.ID != paris || p.Location.Name != "Paris" || len(p.Content) != 2 {
		t.Fatalf("created pool %+v", p)
	}

	// A standalone pool without location: asset/location are null, content [].
	res = a.Do(http.MethodPost, "/api/v1/storage/pools", map[string]any{
		"name": "nas", "type": "nfs", "total_bytes": 0, "shared": true}).Expect(t, 201)
	if rawField(t, res.Body, "asset") != "null" || rawField(t, res.Body, "location") != "null" ||
		rawField(t, res.Body, "content") != "[]" {
		t.Fatalf("standalone pool %s", res.Body)
	}
	var nas storage.Pool
	res.JSON(t, &nas)

	// List and filters.
	var list struct {
		Items  []storage.Pool `json:"items"`
		Total  int            `json:"total"`
		Limit  int            `json:"limit"`
		Offset int            `json:"offset"`
	}
	a.Do(http.MethodGet, "/api/v1/storage/pools", nil).Expect(t, 200).JSON(t, &list)
	if list.Total != 2 || list.Limit != 50 || list.Items[0].Name != "local-zfs" {
		t.Fatalf("list %+v", list)
	}
	for q, want := range map[string]int{
		"?location_id=" + paris: 1, "?asset_id=" + srv: 1, "?type=nfs": 1, "?source=proxmox": 0,
		"?q=zfs": 1, "?q=pve1": 1, "?limit=1": 2, "?sort=-usage_pct": 2,
	} {
		a.Do(http.MethodGet, "/api/v1/storage/pools"+q, nil).Expect(t, 200).JSON(t, &list)
		if list.Total != want {
			t.Errorf("%s: total %d, want %d", q, list.Total, want)
		}
	}
	a.Do(http.MethodGet, "/api/v1/storage/pools?type=floppy", nil).Expect(t, 422)
	a.Do(http.MethodGet, "/api/v1/storage/pools?sort=password_hash", nil).Expect(t, 422)
	a.Do(http.MethodGet, "/api/v1/storage/pools?asset_id=nope", nil).Expect(t, 422)

	// Get / patch.
	a.Do(http.MethodGet, "/api/v1/storage/pools/"+p.ID, nil).Expect(t, 200)
	a.Do(http.MethodGet, "/api/v1/storage/pools/6f1c2a0e-1111-4222-8333-444455556666", nil).Expect(t, 404)
	a.Do(http.MethodGet, "/api/v1/storage/pools/not-a-uuid", nil).Expect(t, 404)
	a.Do(http.MethodPatch, "/api/v1/storage/pools/"+p.ID, map[string]any{"used_bytes": 101 * gib}).Expect(t, 422)
	a.Do(http.MethodPatch, "/api/v1/storage/pools/"+p.ID, map[string]any{"bogus": 1}).Expect(t, 422)
	// Wrongly typed values are client errors, never 500s.
	for _, body := range []map[string]any{{"asset_id": 123}, {"total_bytes": "big"}, {"content": "images"}} {
		if r := a.Do(http.MethodPatch, "/api/v1/storage/pools/"+p.ID, body); r.Status != 400 && r.Status != 422 {
			t.Fatalf("%v: %d %s", body, r.Status, r.Body)
		}
	}
	a.Do(http.MethodPatch, "/api/v1/storage/pools/"+p.ID, map[string]any{
		"used_bytes": 90 * gib, "asset_id": nil, "notes": "moved"}).Expect(t, 200).JSON(t, &p)
	if p.Asset != nil || p.Location != nil || p.UsagePct != 90 || p.Notes != "moved" || p.Name != "local-zfs" {
		t.Fatalf("patched pool %+v", p)
	}

	// Discovered pools: only location_id and notes are editable.
	var disc string
	h.scalar(&disc, `INSERT INTO storage_pools (asset_id, name, type, total_bytes, used_bytes, source, external_ref)
	                 VALUES ($1, 'ceph', 'ceph', 1000, 10, 'proxmox', 'pve:c1:storage:shared:ceph') RETURNING id`, srv)
	res = a.Do(http.MethodPatch, "/api/v1/storage/pools/"+disc, map[string]any{"name": "x", "total_bytes": 1, "notes": "n"}).Expect(t, 422)
	if d := errorDetails(t, res); d["name"] == "" || d["total_bytes"] == "" || len(d) != 2 {
		t.Fatalf("discovered patch details %v", d)
	}
	lyon := h.insertLocation("Lyon")
	var dp storage.Pool
	a.Do(http.MethodPatch, "/api/v1/storage/pools/"+disc, map[string]any{"location_id": lyon, "notes": "cluster"}).
		Expect(t, 200).JSON(t, &dp)
	if dp.Location == nil || dp.Location.ID != lyon || dp.Notes != "cluster" || dp.Name != "ceph" || dp.Source != "proxmox" ||
		dp.ExternalRef == nil || *dp.ExternalRef != "pve:c1:storage:shared:ceph" {
		t.Fatalf("discovered pool %+v", dp)
	}
	a.Do(http.MethodPatch, "/api/v1/storage/pools/"+disc, map[string]any{"location_id": "6f1c2a0e-1111-4222-8333-444455556666"}).Expect(t, 422)

	// Delete.
	a.Do(http.MethodDelete, "/api/v1/storage/pools/"+nas.ID, nil).Expect(t, 204)
	a.Do(http.MethodDelete, "/api/v1/storage/pools/"+nas.ID, nil).Expect(t, 404)
	a.Do(http.MethodDelete, "/api/v1/storage/pools/"+disc, nil).Expect(t, 204)

	h.expectAudit(map[string]int{"storage.pool.create": 2, "storage.pool.update": 2, "storage.pool.delete": 2})
}

func TestAllocations(t *testing.T) {
	h := newHarness(t)
	a := h.admin
	srv := h.insertServer("pve1", nil)
	var vm string
	h.scalar(&vm, `INSERT INTO assets (kind, name, parent_id) VALUES ('vm', 'web', $1) RETURNING id`, srv)

	var p storage.Pool
	a.Do(http.MethodPost, "/api/v1/storage/pools", map[string]any{"name": "thin", "type": "lvm-thin", "asset_id": srv,
		"total_bytes": 100 * gib}).Expect(t, 201).JSON(t, &p)

	res := a.Do(http.MethodPost, "/api/v1/storage/allocations", map[string]any{"pool_id": "6f1c2a0e-1111-4222-8333-444455556666", "size_bytes": 1}).Expect(t, 422)
	if d := errorDetails(t, res); d["pool_id"] != "does not exist" {
		t.Fatalf("details %v", d)
	}
	a.Do(http.MethodPost, "/api/v1/storage/allocations", map[string]any{"pool_id": p.ID}).Expect(t, 422)
	a.Do(http.MethodPost, "/api/v1/storage/allocations", map[string]any{"pool_id": p.ID, "size_bytes": -1}).Expect(t, 422)

	res = a.Do(http.MethodPost, "/api/v1/storage/allocations", map[string]any{
		"pool_id": p.ID, "asset_id": vm, "name": "vm-101-disk-0", "size_bytes": 80 * gib}).Expect(t, 201)
	assertExactKeys(t, "StorageAllocation", res.Body, "id", "pool", "asset", "name", "size_bytes", "source", "notes",
		"created_at", "updated_at")
	var al storage.Allocation
	res.JSON(t, &al)
	if al.Pool.ID != p.ID || al.Pool.Name != "thin" || al.Asset == nil || al.Asset.Kind != "vm" || al.Source != "manual" {
		t.Fatalf("allocation %+v", al)
	}
	var al2 storage.Allocation
	a.Do(http.MethodPost, "/api/v1/storage/allocations", map[string]any{"pool_id": p.ID, "size_bytes": 40 * gib}).
		Expect(t, 201).JSON(t, &al2)
	if rawField(t, a.Do(http.MethodGet, "/api/v1/storage/allocations?asset_id="+vm, nil).Body, "total") != "1" {
		t.Fatal("asset filter")
	}

	// The pool reflects its allocations (thin provisioning: overcommitted).
	a.Do(http.MethodGet, "/api/v1/storage/pools/"+p.ID, nil).Expect(t, 200).JSON(t, &p)
	if p.AllocatedBytes != 120*gib || p.AllocationCount != 2 || p.OvercommitPct != 120 {
		t.Fatalf("pool allocations %+v", p)
	}

	a.Do(http.MethodPatch, "/api/v1/storage/allocations/"+al.ID, map[string]any{"size_bytes": 50 * gib, "asset_id": nil}).
		Expect(t, 200).JSON(t, &al)
	if al.SizeBytes != 50*gib || al.Asset != nil || al.Name != "vm-101-disk-0" {
		t.Fatalf("patched allocation %+v", al)
	}
	a.Do(http.MethodPatch, "/api/v1/storage/allocations/"+al.ID, map[string]any{"pool_id": "6f1c2a0e-1111-4222-8333-444455556666"}).Expect(t, 422)

	// Discovered allocations are read-only.
	var disc string
	h.scalar(&disc, `INSERT INTO storage_allocations (pool_id, asset_id, name, size_bytes, source, external_ref)
	                 VALUES ($1, $2, 'vm-102-disk-0', 10, 'proxmox', 'x') RETURNING id`, p.ID, vm)
	a.Do(http.MethodPatch, "/api/v1/storage/allocations/"+disc, map[string]any{"notes": "x"}).Expect(t, 422)
	a.Do(http.MethodDelete, "/api/v1/storage/allocations/"+disc, nil).Expect(t, 422)

	var list struct {
		Items []json.RawMessage `json:"items"`
		Total int               `json:"total"`
	}
	a.Do(http.MethodGet, "/api/v1/storage/allocations?pool_id="+p.ID, nil).Expect(t, 200).JSON(t, &list)
	if list.Total != 3 || len(list.Items) != 3 {
		t.Fatalf("allocations %+v", list)
	}

	a.Do(http.MethodDelete, "/api/v1/storage/allocations/"+al2.ID, nil).Expect(t, 204)
	a.Do(http.MethodDelete, "/api/v1/storage/allocations/"+al2.ID, nil).Expect(t, 404)

	h.expectAudit(map[string]int{"storage.allocation.create": 2, "storage.allocation.update": 1, "storage.allocation.delete": 1})
}

func TestSummary(t *testing.T) {
	h := newHarness(t)
	a := h.admin

	var s storage.Summary
	res := a.Do(http.MethodGet, "/api/v1/storage/summary", nil).Expect(t, 200)
	assertExactKeys(t, "StorageSummary", res.Body, "total_bytes", "used_bytes", "free_bytes", "allocated_bytes",
		"usage_pct", "overcommit_pct", "pools", "by_type", "backup", "warnings")
	if rawField(t, res.Body, "by_type") != "[]" || rawField(t, res.Body, "warnings") != "[]" {
		t.Fatalf("empty summary %s", res.Body)
	}

	srv := h.insertServer("pve1", nil)
	var full storage.Pool
	a.Do(http.MethodPost, "/api/v1/storage/pools", map[string]any{"name": "full", "type": "zfs", "asset_id": srv,
		"total_bytes": 1000, "used_bytes": 900}).Expect(t, 201).JSON(t, &full)
	// A shared Proxmox storage is one row whatever the number of nodes.
	h.exec(`INSERT INTO storage_pools (name, type, total_bytes, used_bytes, shared, source, external_ref)
	        VALUES ('ceph', 'ceph', 3000, 300, true, 'proxmox', 'pve:c1:storage:shared:ceph')`)
	h.exec(`INSERT INTO storage_allocations (pool_id, size_bytes) VALUES ($1, 500)`, full.ID)
	a.Do(http.MethodPost, "/api/v1/backups/targets", map[string]any{"name": "pbs", "type": "pbs", "capacity_source": "manual",
		"total_bytes": 200, "used_bytes": 50}).Expect(t, 201)

	a.Do(http.MethodGet, "/api/v1/storage/summary", nil).Expect(t, 200).JSON(t, &s)
	if s.TotalBytes != 4000 || s.UsedBytes != 1200 || s.FreeBytes != 2800 || s.AllocatedBytes != 500 ||
		s.UsagePct != 30 || s.OvercommitPct != 12.5 || s.Pools != 2 || len(s.ByType) != 2 || s.ByType[0].Type != "ceph" {
		t.Fatalf("summary %+v", s)
	}
	if len(s.Warnings) != 1 || s.Warnings[0].PoolID != full.ID || s.Warnings[0].UsagePct != 90 {
		t.Fatalf("warnings %+v", s.Warnings)
	}
	if s.Backup.TotalBytes != 200 || s.Backup.UsedBytes != 50 || s.Backup.FreeBytes != 150 || s.Backup.UsagePct != 25 || s.Backup.Targets != 1 {
		t.Fatalf("backup %+v", s.Backup)
	}

	// The warning threshold follows the settings.
	if err := h.deps.Settings.Set(t.Context(), "alerts.storage_warn_pct", int64(95)); err != nil {
		t.Fatal(err)
	}
	a.Do(http.MethodGet, "/api/v1/storage/summary", nil).Expect(t, 200).JSON(t, &s)
	if len(s.Warnings) != 0 {
		t.Fatalf("warnings above 95%%: %+v", s.Warnings)
	}
}

func TestStoragePermissions(t *testing.T) {
	h := newHarness(t)
	var p storage.Pool
	h.admin.Do(http.MethodPost, "/api/v1/storage/pools", map[string]any{"name": "p", "type": "dir", "total_bytes": 1}).
		Expect(t, 201).JSON(t, &p)

	v := h.viewer()
	for _, path := range []string{"/api/v1/storage/summary", "/api/v1/storage/pools", "/api/v1/storage/pools/" + p.ID,
		"/api/v1/storage/allocations", "/api/v1/backups/targets", "/api/v1/backups/jobs"} {
		v.Do(http.MethodGet, path, nil).Expect(t, 200)
	}
	writes := []struct{ method, path string }{
		{http.MethodPost, "/api/v1/storage/pools"},
		{http.MethodPatch, "/api/v1/storage/pools/" + p.ID},
		{http.MethodDelete, "/api/v1/storage/pools/" + p.ID},
		{http.MethodPost, "/api/v1/storage/allocations"},
		{http.MethodPatch, "/api/v1/storage/allocations/" + p.ID},
		{http.MethodDelete, "/api/v1/storage/allocations/" + p.ID},
		{http.MethodPost, "/api/v1/backups/targets"},
		{http.MethodPatch, "/api/v1/backups/targets/" + p.ID},
		{http.MethodDelete, "/api/v1/backups/targets/" + p.ID},
		{http.MethodPost, "/api/v1/backups/jobs"},
		{http.MethodPatch, "/api/v1/backups/jobs/" + p.ID},
		{http.MethodDelete, "/api/v1/backups/jobs/" + p.ID},
		{http.MethodPost, "/api/v1/backups/jobs/" + p.ID + "/report"},
	}
	for _, w := range writes {
		if r := v.Do(w.method, w.path, map[string]any{}); r.Status != 403 {
			t.Errorf("viewer %s %s: %d", w.method, w.path, r.Status)
		}
	}

	// Tokens are limited to their scopes; anonymous callers are rejected.
	ro := h.tokenClient("storage:read")
	ro.Do(http.MethodGet, "/api/v1/storage/pools", nil).Expect(t, 200)
	ro.Do(http.MethodPost, "/api/v1/storage/pools", map[string]any{"name": "x", "type": "dir", "total_bytes": 1}).Expect(t, 403)
	other := h.tokenClient("assets:read")
	other.Do(http.MethodGet, "/api/v1/storage/summary", nil).Expect(t, 403)
	authtest.NewClient(t, h.h).Do(http.MethodGet, "/api/v1/storage/pools", nil).Expect(t, 401)
	h.expectAudit(map[string]int{"storage.pool.create": 1, "storage.pool.update": 0, "storage.pool.delete": 0})
}
