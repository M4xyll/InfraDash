package discovery_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/discovery"
	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/pkg/protocol"
)

const cluster = "lab"

// env is an isolated database with a Reconciler and a bus subscription.
type env struct {
	t    *testing.T
	ctx  context.Context
	pool *pgxpool.Pool
	deps *core.Deps
	rec  *discovery.Reconciler
	sub  *events.Subscription
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := authtest.NewDB(t)
	deps := authtest.NewDeps(t, pool)
	sub := deps.Bus.Subscribe("discovery-test", 20000)
	t.Cleanup(sub.Close)
	return &env{t: t, ctx: context.Background(), pool: pool, deps: deps, rec: discovery.New(deps), sub: sub}
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(e.ctx, sql, args...); err != nil {
		e.t.Fatalf("exec %q: %v", sql, err)
	}
}

func (e *env) scalar(dst any, sql string, args ...any) {
	e.t.Helper()
	if err := e.pool.QueryRow(e.ctx, sql, args...).Scan(dst); err != nil {
		e.t.Fatalf("query %q: %v", sql, err)
	}
}

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	e.scalar(&n, sql, args...)
	return n
}

func (e *env) location(name string) string {
	e.t.Helper()
	var id string
	e.scalar(&id, `INSERT INTO locations (name) VALUES ($1) RETURNING id`, name)
	return id
}

// server inserts a server asset with the given source and optional location.
func (e *env) server(name, source string, locationID *string) string {
	e.t.Helper()
	var id string
	e.scalar(&id, `INSERT INTO assets (kind, name, source, location_id) VALUES ('server', $1, $2, $3) RETURNING id`,
		name, source, locationID)
	return id
}

func (e *env) subnet(cidr string) string {
	e.t.Helper()
	var id string
	e.scalar(&id, `INSERT INTO ip_subnets (cidr) VALUES ($1) RETURNING id`, cidr)
	return id
}

func (e *env) apply(assetID string, inv *protocol.Inventory, opts discovery.ApplyOptions) *discovery.Result {
	e.t.Helper()
	if opts.Reporter == "" {
		opts.Reporter = discovery.SourceAgent
	}
	res, err := e.rec.ApplyInventory(e.ctx, assetID, inv, opts)
	if err != nil {
		e.t.Fatalf("ApplyInventory: %v", err)
	}
	return res
}

// drain returns the events published so far, grouped by type.
func (e *env) drain() map[string][]events.Event {
	out := map[string][]events.Event{}
	for {
		select {
		case ev := <-e.sub.C:
			out[ev.Type] = append(out[ev.Type], ev)
		default:
			return out
		}
	}
}

// assetIDs extracts the asset ids of inventory events.
func assetIDs(list []events.Event) map[string]bool {
	out := map[string]bool{}
	for _, ev := range list {
		out[ev.Data.(events.InventoryChangedData).AssetID] = true
	}
	return out
}

// assetRow is the subset of assets columns asserted by the tests.
type assetRow struct {
	ID, Kind, Subtype, Source, Name, Hostname, OS, CPUModel, Image, State, Hypervisor, Description string
	ParentID, LocationID, ExternalRef                                                              *string
	CPUCores                                                                                       *int
	MemoryBytes, DiskBytes                                                                         *int64
	Tags                                                                                           []string
}

const assetCols = `id, kind, subtype, source, name, hostname, os, cpu_model, image, discovered_state, hypervisor,
	description, parent_id, location_id, external_ref, cpu_cores, memory_bytes, disk_bytes, tags`

func (e *env) assetWhere(where string, arg any) (assetRow, bool) {
	e.t.Helper()
	var a assetRow
	err := e.pool.QueryRow(e.ctx, `SELECT `+assetCols+` FROM assets WHERE `+where, arg).Scan(
		&a.ID, &a.Kind, &a.Subtype, &a.Source, &a.Name, &a.Hostname, &a.OS, &a.CPUModel, &a.Image, &a.State,
		&a.Hypervisor, &a.Description, &a.ParentID, &a.LocationID, &a.ExternalRef, &a.CPUCores, &a.MemoryBytes,
		&a.DiskBytes, &a.Tags)
	if err != nil {
		if db.IsNoRows(err) {
			return a, false
		}
		e.t.Fatalf("load asset: %v", err)
	}
	return a, true
}

// Ref returns the external reference ("" when null).
func (a assetRow) Ref() string {
	if a.ExternalRef == nil {
		return ""
	}
	return *a.ExternalRef
}

func (e *env) asset(id string) assetRow {
	e.t.Helper()
	a, ok := e.assetWhere("id = $1", id)
	if !ok {
		e.t.Fatalf("asset %s not found", id)
	}
	return a
}

func (e *env) byRef(ref string) assetRow {
	e.t.Helper()
	a, ok := e.assetWhere("external_ref = $1", ref)
	if !ok {
		e.t.Fatalf("asset with ref %s not found", ref)
	}
	return a
}

func (e *env) hasRef(ref string) bool {
	e.t.Helper()
	_, ok := e.assetWhere("external_ref = $1", ref)
	return ok
}

// --- inventory builders ------------------------------------------------------

func guestRef(kind string, vmid int) string { return protocol.ProxmoxGuestRef(cluster, kind, vmid) }

func storageRef(node, storage string, shared bool) string {
	return protocol.ProxmoxStorageRef(cluster, node, storage, shared)
}

func qemu(vmid int, name, state string, ips ...string) protocol.Guest {
	return protocol.Guest{
		ExternalRef: guestRef("qemu", vmid), Type: "qemu", VMID: vmid, Name: name, State: state,
		CPUs: 2, MemoryMax: 2 << 30, DiskMax: 32 << 30, OSType: "l26", IPAddresses: ips,
		MACAddresses: []string{fmt.Sprintf("bc:24:11:00:00:%02x", vmid%256)},
	}
}

func lxc(vmid int, name, state string, ips ...string) protocol.Guest {
	return protocol.Guest{
		ExternalRef: guestRef("lxc", vmid), Type: "lxc", VMID: vmid, Name: name, State: state,
		CPUs: 1, MemoryMax: 512 << 20, DiskMax: 8 << 30, OSType: "debian", IPAddresses: ips,
	}
}

func disk(vmid int, node, storage string, n int, size uint64) protocol.GuestDisk {
	vol := fmt.Sprintf("%s:vm-%d-disk-%d", storage, vmid, n)
	return protocol.GuestDisk{
		ExternalRef: protocol.ProxmoxDiskRef(cluster, vol), StorageRef: storageRef(node, storage, false),
		Name: fmt.Sprintf("scsi%d", n), Volume: vol, SizeBytes: size,
	}
}

// ctrRef is the stored reference of a container reported by host: Docker
// references are namespaced with the host's asset id.
func ctrRef(host, id string) string {
	return protocol.NamespacedRef(host, protocol.DockerContainerRef(id))
}

// expireAbsence moves every running absence grace period into the past, as
// if the guests had been absent for longer than the grace.
func (e *env) expireAbsence() {
	e.t.Helper()
	e.exec(`UPDATE assets SET absent_since = absent_since - interval '1 day' WHERE absent_since IS NOT NULL`)
}

func container(id, name, image, state string) protocol.Container {
	return protocol.Container{ExternalRef: protocol.DockerContainerRef(id), ID: id, Name: "/" + name, Image: image, State: state}
}

// nodeInventory is a complete inventory of a Proxmox node named node.
func nodeInventory(node string) *protocol.Inventory {
	return &protocol.Inventory{
		Host: protocol.HostInfo{
			Hostname: node, OS: "linux", Platform: "debian", PlatformVersion: "12.5", CPUModel: "AMD EPYC",
			CPUCores: 8, CPUThreads: 16, MemoryTotal: 64 << 30,
		},
		Interfaces: []protocol.NetInterface{
			{Name: "vmbr0", MAC: "aa:bb:cc:dd:ee:01", Addresses: []string{"192.0.2.10/24", "fe80::1/64"}, IsUp: true, IsUplink: true, IsVirtual: true, MTU: 1500},
			{Name: "docker0", MAC: "02:42:00:00:00:01", Addresses: []string{"172.17.0.1/16"}, IsVirtual: true},
			{Name: "lo", Addresses: []string{"127.0.0.1/8", "::1/128"}},
		},
		Filesystems: []protocol.Filesystem{
			{Mountpoint: "/", Device: "/dev/sda1", FSType: "ext4", Total: 100 << 30, Used: 20 << 30},
			{Mountpoint: "/mnt/backup", Device: "/dev/sdb1", FSType: "xfs", Total: 4 << 40, Used: 1 << 40},
		},
		Hypervisor:         "proxmox",
		Proxmox:            &protocol.ProxmoxInfo{Version: "8.2.4", ClusterID: cluster, Node: node},
		Guests:             []protocol.Guest{},
		Containers:         []protocol.Container{},
		StoragePools:       []protocol.StoragePool{},
		GuestsComplete:     true,
		ContainersComplete: true,
		StorageComplete:    true,
	}
}
