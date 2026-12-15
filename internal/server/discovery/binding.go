package discovery

import (
	"strings"

	"github.com/infradash/infradash/pkg/protocol"
)

// binding is the Proxmox identity a reporter is trusted for: the cluster
// and node of its asset's node reference. The zero value trusts nothing.
//
// It is what makes "the guests placed under it" (docs/security.md T9)
// unforgeable: a guest/storage reference names its cluster, and only the
// nodes of that cluster (whose root accounts trust each other anyway: a
// Proxmox cluster shares /etc/pve and root SSH keys) or the agentless
// integration connected to it may report it.
type binding struct {
	Cluster string
	Node    string
}

func (b binding) ok() bool { return b.Cluster != "" && b.Node != "" }

// acceptsGuest tells whether the reporter may report this guest: a VM/LXC
// of its own cluster. Within a cluster any node may (live migration).
func (b binding) acceptsGuest(ref string) bool {
	r, ok := parsePVERef(ref)
	return ok && b.ok() && (r.Kind == guestQemu || r.Kind == guestLXC) && r.Cluster == b.Cluster
}

// acceptsPool tells whether the reporter may report this storage reference:
// host-local references are always its own (they are namespaced with its
// asset id); a Proxmox storage must belong to its cluster and, unless it is
// shared, to its node.
func (b binding) acceptsPool(ref string) bool {
	if !strings.HasPrefix(ref, "pve:") {
		return true
	}
	r, ok := parsePVERef(ref)
	if !ok || !b.ok() || r.Kind != refStorage || r.Cluster != b.Cluster {
		return false
	}
	return r.Parts[0] == refShared || r.Parts[0] == b.Node
}

// acceptsDisk is acceptsPool for guest disk references.
func (b binding) acceptsDisk(ref string) bool {
	if !strings.HasPrefix(ref, "pve:") {
		return true
	}
	r, ok := parsePVERef(ref)
	return ok && b.ok() && r.Kind == refDisk && r.Cluster == b.Cluster
}

// refPrefix is the prefix shared by every reference of the bound cluster
// ("" when unbound).
func (b binding) refPrefix() string {
	if !b.ok() {
		return ""
	}
	return "pve:" + b.Cluster + ":"
}

// reporterBinding derives the reporter's trusted Proxmox identity from its
// asset's stored node reference (set by the agentless integration, or by
// the agent's first inventory carrying a Proxmox identity, see
// applyHostFacts). Only server assets are Proxmox nodes: an in-guest agent
// (kind vm) can never become one. An agent must moreover still report that
// same identity — one that reports another (renamed node, joined cluster, or
// forged) is not trusted for either.
func reporterBinding(rep *reportingAsset, reportedNodeRef string, opts ApplyOptions) binding {
	if opts.IgnoreProxmox || rep.Kind != "server" || rep.Facts.ExternalRef == nil {
		return binding{}
	}
	stored := *rep.Facts.ExternalRef
	cluster, node, ok := parseNodeRef(stored)
	if !ok {
		return binding{}
	}
	if opts.Reporter != SourceProxmox && reportedNodeRef != stored {
		return binding{}
	}
	return binding{Cluster: cluster, Node: node}
}

// acceptedGuests returns the valid reported guests (see reportedGuests) the
// reporter may report, in lock order.
func acceptedGuests(bind binding, list []protocol.Guest) []protocol.Guest {
	out := reportedGuests(list)
	kept := out[:0]
	for _, g := range out {
		if bind.acceptsGuest(g.ExternalRef) {
			kept = append(kept, g)
		}
	}
	return kept
}

// logRefused reports Proxmox data dropped because it lies outside the
// reporter's bound identity: a node whose identity changed (renamed, joined
// a cluster), an agent duplicating a node already represented by another
// asset, or a hostile report.
func (r *Reconciler) logRefused(rep *reportingAsset, bind binding, inv *protocol.Inventory, accepted int) {
	guests := len(reportedGuests(inv.Guests)) - accepted
	pools := 0
	for _, p := range inv.StoragePools {
		if !bind.acceptsPool(clean(p.ExternalRef, maxShortLen)) {
			pools++
		}
	}
	if guests == 0 && pools == 0 {
		return
	}
	bound := ""
	if rep.Facts.ExternalRef != nil {
		bound = *rep.Facts.ExternalRef
	}
	r.log.Warn("discovery: Proxmox data outside the reporter's bound identity ignored",
		"asset_id", rep.ID, "bound_ref", bound, "reported_node_ref", proxmoxNodeRef(inv),
		"guests", guests, "storages", pools)
}
