package integrations

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/infradash/infradash/internal/server/apitypes"
	"github.com/infradash/infradash/internal/server/discovery"
	"github.com/infradash/infradash/pkg/protocol"
	"github.com/infradash/infradash/pkg/proxmox"
)

// inventorySink is the part of *discovery.Reconciler used by the sync
// (an interface so the sync can be tested without the reconciler).
type inventorySink interface {
	EnsureProxmoxNode(ctx context.Context, nodeRef, nodeName string) (string, error)
	ApplyInventory(ctx context.Context, assetID string, inv *protocol.Inventory, opts discovery.ApplyOptions) (*discovery.Result, error)
	ApplyGuestReports(ctx context.Context, reportingAssetID string, reports []protocol.GuestReport, at time.Time) error
}

var _ inventorySink = (*discovery.Reconciler)(nil)

// proxmoxEnv is the state shared by every Proxmox runner of the module.
type proxmoxEnv struct {
	sink inventorySink
	// hasAgent reports whether a node asset has an active agent.
	hasAgent func(ctx context.Context, assetID string) (bool, error)
	rates    *rateTrackers
	log      *slog.Logger
}

// Sync discovers the whole cluster and reconciles it node by node.
func (r *proxmoxRunner) Sync(ctx context.Context) (apitypes.OKMessage, error) {
	snap, err := proxmox.Discover(ctx, r.client, proxmox.DiscoverOptions{WithDetails: true, WithGuestIPs: true})
	if err != nil {
		return apitypes.OKMessage{}, explainProxmoxError(err)
	}
	st, err := r.env.apply(ctx, r.inst.ID, snap)
	if err != nil {
		return apitypes.OKMessage{}, err
	}
	return apitypes.OKMessage{OK: true, Message: st.message()}, nil
}

// syncStats summarises a successful sync.
type syncStats struct {
	nodes, guests, storages, warnings int
}

func (s syncStats) message() string {
	msg := fmt.Sprintf("Synchronised %d node(s), %d guest(s), %d storage(s)", s.nodes, s.guests, s.storages)
	if s.warnings > 0 {
		msg += fmt.Sprintf(" with %d warning(s)", s.warnings)
	}
	return msg
}

// apply reconciles a snapshot: one inventory per node (reported by the node
// asset), then live guest metrics. A failing node does not stop the others;
// the sync then fails with a message naming the nodes.
func (e *proxmoxEnv) apply(ctx context.Context, integrationID string, snap *proxmox.Snapshot) (syncStats, error) {
	st := syncStats{warnings: len(snap.Warnings)}
	for _, w := range snap.Warnings {
		e.log.Debug("integrations: proxmox warning", "integration_id", integrationID, "warning", w)
	}
	nodeAssets := map[string]string{}
	var failed []string
	for _, ni := range buildNodeInventories(snap) {
		assetID, err := e.applyNode(ctx, ni)
		if err != nil {
			if ctx.Err() != nil {
				return st, ctx.Err()
			}
			e.log.Warn("integrations: proxmox node reconciliation failed",
				"integration_id", integrationID, "node", ni.Node.Name, "err", err)
			failed = append(failed, ni.Node.Name)
			continue
		}
		nodeAssets[ni.Node.Name] = assetID
		st.nodes++
		st.guests += len(ni.Inv.Guests)
		st.storages += len(ni.Inv.StoragePools)
	}

	// The tracker is fed even when nodes failed, so rates stay continuous.
	reports := e.rates.get(integrationID).Update(snap.Live, snap.CollectedAt)
	for _, g := range groupReportsByNode(snap.Live, reports) {
		assetID, ok := nodeAssets[g.node]
		if !ok {
			continue
		}
		if err := e.sink.ApplyGuestReports(ctx, assetID, g.reports, snap.CollectedAt); err != nil {
			if ctx.Err() != nil {
				return st, ctx.Err()
			}
			e.log.Warn("integrations: proxmox live metrics failed",
				"integration_id", integrationID, "node", g.node, "err", err)
		}
	}
	if len(failed) > 0 {
		return st, &publicError{msg: fmt.Sprintf("Could not store the inventory of node(s) %s (see the server logs)",
			strings.Join(failed, ", "))}
	}
	return st, nil
}

// applyNode resolves (or creates) the node asset and reconciles its inventory.
func (e *proxmoxEnv) applyNode(ctx context.Context, ni nodeInventory) (string, error) {
	assetID, err := e.sink.EnsureProxmoxNode(ctx, ni.Node.Ref, ni.Node.Name)
	if err != nil {
		return "", fmt.Errorf("ensure node asset: %w", err)
	}
	agent, err := e.hasAgent(ctx, assetID)
	if err != nil {
		return "", fmt.Errorf("check node agent: %w", err)
	}
	_, err = e.sink.ApplyInventory(ctx, assetID, ni.Inv, discovery.ApplyOptions{
		Reporter:        discovery.SourceProxmox,
		SkipInterfaces:  true,
		SkipFilesystems: true,
		// An agent on the node reports precise host facts; an offline node
		// reports zeros that must not overwrite the last known values.
		SkipHostFacts: agent || !ni.Node.Online,
	})
	if err != nil {
		return "", fmt.Errorf("apply inventory: %w", err)
	}
	return assetID, nil
}

// nodeInventory is the inventory reported for one Proxmox node.
type nodeInventory struct {
	Node proxmox.NodeSnapshot
	Inv  *protocol.Inventory
}

// buildNodeInventories splits a cluster snapshot into per-node inventories:
// each node gets its guests and local storages; shared storages (reported
// once by Discover) go to the first online node only. That node comes first
// so shared pools exist before other nodes reference them through guest
// disks. Completeness flags are the snapshot's; containers are unknown to
// the Proxmox API.
func buildNodeInventories(snap *proxmox.Snapshot) []nodeInventory {
	holder := ""
	for _, n := range snap.Nodes {
		if n.Online {
			holder = n.Name
			break
		}
	}
	out := make([]nodeInventory, 0, len(snap.Nodes))
	for _, n := range snap.Nodes {
		inv := &protocol.Inventory{
			Host:               nodeHostInfo(snap, n),
			Interfaces:         []protocol.NetInterface{},
			Filesystems:        []protocol.Filesystem{},
			Hypervisor:         "proxmox",
			Proxmox:            &protocol.ProxmoxInfo{Version: snap.Version, ClusterID: snap.ClusterID, Node: n.Name},
			Guests:             []protocol.Guest{},
			Containers:         []protocol.Container{},
			StoragePools:       []protocol.StoragePool{},
			GuestsComplete:     snap.GuestsComplete,
			ContainersComplete: false,
			StorageComplete:    snap.StorageComplete,
		}
		for _, g := range snap.Guests {
			if g.Node == n.Name {
				inv.Guests = append(inv.Guests, g.Guest)
			}
		}
		for _, s := range snap.Storage {
			if s.Node == n.Name || (s.Node == "" && n.Name == holder) {
				inv.StoragePools = append(inv.StoragePools, s.Pool)
			}
		}
		ni := nodeInventory{Node: n, Inv: inv}
		if n.Name == holder {
			out = append([]nodeInventory{ni}, out...)
		} else {
			out = append(out, ni)
		}
	}
	return out
}

// nodeHostInfo derives host facts from the node listing. The pve-manager
// version is only known for the node serving the API.
func nodeHostInfo(snap *proxmox.Snapshot, n proxmox.NodeSnapshot) protocol.HostInfo {
	h := protocol.HostInfo{
		Hostname:           n.Name,
		OS:                 "linux",
		Platform:           "Proxmox VE",
		VirtualizationRole: "host",
		CPUThreads:         n.CPUs,
		MemoryTotal:        n.MemoryTotal,
	}
	if n.Name == snap.LocalNode || len(snap.Nodes) == 1 {
		h.PlatformVersion = snap.Version
	}
	if n.Online && n.Uptime > 0 && !snap.CollectedAt.IsZero() {
		h.BootTime = snap.CollectedAt.Add(-time.Duration(n.Uptime) * time.Second).Truncate(time.Second).UTC()
	}
	return h
}

// nodeReports are the live reports of the guests of one node.
type nodeReports struct {
	node    string
	reports []protocol.GuestReport
}

// groupReportsByNode assigns each report to the node hosting the guest (as
// given by the live counters), keeping the order of first appearance.
func groupReportsByNode(live []proxmox.GuestCounters, reports []protocol.GuestReport) []nodeReports {
	nodeOf := make(map[string]string, len(live))
	for _, c := range live {
		if _, dup := nodeOf[c.Ref]; !dup {
			nodeOf[c.Ref] = c.Node
		}
	}
	idx := map[string]int{}
	var out []nodeReports
	for _, r := range reports {
		node, ok := nodeOf[r.ExternalRef]
		if !ok || node == "" {
			continue
		}
		i, seen := idx[node]
		if !seen {
			i = len(out)
			idx[node] = i
			out = append(out, nodeReports{node: node})
		}
		out[i].reports = append(out[i].reports, r)
	}
	return out
}
