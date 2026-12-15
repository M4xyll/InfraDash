// Package discovery reconciles what agents and the agentless Proxmox
// integration discover (docs/agent-protocol.md §3 step 5 and §6) into the
// inventory: host facts, interfaces, filesystems, guests (VMs/LXC), containers,
// storage pools and allocations, IP addresses, agent-measured backup capacity,
// and live guest metrics.
//
// CONTRACT FILE: the signatures below are consumed by the telemetry module
// (agent reports) and the integrations module (Proxmox sync). The discovery
// team owns this package and replaces the placeholder bodies; signatures must
// not change without coordinating.
package discovery

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/internal/server/livecache"
	"github.com/infradash/infradash/pkg/protocol"
)

// Sources of discovered rows (assets.source, storage_pools.source...).
const (
	SourceAgent   = "agent"
	SourceProxmox = "proxmox"
)

// Errors returned for caller mistakes (other errors are internal).
var (
	// ErrAssetNotFound: the reporting asset does not exist (deleted meanwhile).
	ErrAssetNotFound = errors.New("discovery: reporting asset not found")
	// ErrInvalidArgument: malformed asset id, nil inventory, bad node reference.
	ErrInvalidArgument = errors.New("discovery: invalid argument")
)

// ApplyOptions tunes an inventory reconciliation.
type ApplyOptions struct {
	// Reporter identifies who reports: SourceAgent (agent on the host) or
	// SourceProxmox (agentless integration).
	Reporter string
	// Skip* disable sections the reporter cannot observe, so they are neither
	// overwritten nor reconciled (e.g. the Proxmox API knows nothing about a
	// node's filesystems or Docker containers).
	SkipHostFacts   bool
	SkipInterfaces  bool
	SkipFilesystems bool
	SkipIPs         bool
	// IgnoreProxmox drops every Proxmox guest and storage of the inventory
	// whatever it claims: the reporter is an agent whose Proxmox collection
	// an administrator disabled (agents.collect_proxmox = false).
	IgnoreProxmox bool
}

// Result lists the inventory changes made (events are already published).
type Result struct {
	Created []events.InventoryChangedData
	Updated []events.InventoryChangedData
	Deleted []events.InventoryChangedData
}

// Reconciler applies discovered data to the database.
type Reconciler struct {
	db   *pgxpool.Pool
	bus  *events.Bus
	live *livecache.Cache
	log  *slog.Logger
}

// New creates a Reconciler from the shared dependencies.
func New(d *core.Deps) *Reconciler {
	log := d.Log
	if log == nil {
		log = slog.Default()
	}
	return &Reconciler{db: d.DB, bus: d.Bus, live: d.Live, log: log}
}

// ApplyInventory reconciles a full inventory reported for assetID (the agent's
// asset, or the Proxmox node asset for the integration) in one transaction,
// then publishes asset.created / asset.updated / asset.deleted events.
//
// Reports are untrusted: Proxmox guests and storages are only accepted
// within the reporter's bound Proxmox identity (see reporterBinding), and
// host-local references (containers, ZFS pools) are namespaced with assetID,
// so a reporter can never take over another host's rows.
func (r *Reconciler) ApplyInventory(ctx context.Context, assetID string, inv *protocol.Inventory, opts ApplyOptions) (*Result, error) {
	return r.applyInventory(ctx, assetID, inv, opts)
}

// ApplyGuestReports records live metrics of guests/containers reported by
// reportingAssetID: one metric_samples row per known guest (ts = at truncated to
// the second, ON CONFLICT DO NOTHING), live cache update, metrics.live events,
// and assets.discovered_state updates. Unknown external refs are ignored (they
// appear after the next inventory).
//
// Only guests currently placed under reportingAssetID are "known" (container
// references are namespaced with it like in inventories): a reporter cannot
// write metrics or states of another host's guests, and a guest that just
// migrated is picked up after the next inventory moves it. A guest whose
// own in-guest agent is online gets no sample/live update from here (its
// agent's reports are its metric source); its state is still updated.
func (r *Reconciler) ApplyGuestReports(ctx context.Context, reportingAssetID string, reports []protocol.GuestReport, at time.Time) error {
	return r.applyGuestReports(ctx, reportingAssetID, reports, at)
}

// EnsureProxmoxNode returns the server asset representing a Proxmox node for the
// agentless integration: the asset whose external_ref equals nodeRef, else a
// unique server (kind=server) whose name or hostname equals nodeName
// (case-insensitive) — which then gets external_ref=nodeRef and
// hypervisor='proxmox' — else a newly created server (source='proxmox').
//
// Servers already linked to another reference are not candidates for the
// name match. Publishes asset.updated (linked) or asset.created (new).
func (r *Reconciler) EnsureProxmoxNode(ctx context.Context, nodeRef, nodeName string) (string, error) {
	return r.ensureProxmoxNode(ctx, nodeRef, nodeName)
}
