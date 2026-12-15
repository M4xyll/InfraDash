package proxmox

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
)

// Discovery defaults and bounds.
const (
	DefaultPerGuestTimeout = 2 * time.Second
	DefaultConcurrency     = 4
	maxConcurrency         = 16
)

// DiscoverOptions tunes Discover.
type DiscoverOptions struct {
	// Node restricts discovery to one node ("" = every node).
	Node string
	// LocalOnly restricts discovery to the node serving the API (agent mode).
	// It takes precedence over Node.
	LocalOnly bool
	// WithDetails fetches every guest config (disks, MACs, OS type). Without
	// it, Snapshot.StorageComplete is always false (guest disks are unknown).
	WithDetails bool
	// WithGuestIPs queries the QEMU guest agent / LXC interfaces of running guests.
	WithGuestIPs bool
	// PerGuestTimeout bounds each per-guest call (default 2s).
	PerGuestTimeout time.Duration
	// Concurrency is the number of guests processed in parallel (default 4, max 16).
	Concurrency int
}

func (o DiscoverOptions) withDefaults() DiscoverOptions {
	if o.PerGuestTimeout <= 0 {
		o.PerGuestTimeout = DefaultPerGuestTimeout
	}
	if o.Concurrency <= 0 {
		o.Concurrency = DefaultConcurrency
	}
	if o.Concurrency > maxConcurrency {
		o.Concurrency = maxConcurrency
	}
	return o
}

// Snapshot is a point-in-time view of a Proxmox cluster (or of one node),
// already expressed with protocol types and external references.
type Snapshot struct {
	ClusterID   string // protocol.ProxmoxClusterID: cluster name or "standalone-<node>"
	ClusterName string // "" when standalone
	Version     string // pve-manager version of the queried endpoint
	LocalNode   string // node serving the API ("" if unknown)
	Nodes       []NodeSnapshot
	Guests      []NodeGuest
	Storage     []NodeStorage
	Live        []GuestCounters // raw counters of non-template guests, see RateTracker
	// GuestsComplete is true when the guest list is authoritative (safe to
	// reconcile). StorageComplete is true only when the storage of every node
	// in scope was listed AND every guest config was read (WithDetails): the
	// server reconciles pools and guest disk allocations together, so a guest
	// whose disks are unknown must not look like a guest without disks.
	GuestsComplete  bool
	StorageComplete bool
	// Warnings describe non-fatal problems (per-guest config failures, storage
	// of unreachable nodes...). Messages never contain credentials.
	Warnings    []string
	CollectedAt time.Time // when guest counters were read (UTC)
}

// NodeSnapshot describes a cluster node.
type NodeSnapshot struct {
	Name        string
	Ref         string // protocol.ProxmoxNodeRef
	Online      bool
	CPUs        int
	MemoryTotal uint64
	MemoryUsed  uint64
	Uptime      uint64 // seconds
}

// NodeGuest is a guest with the node currently hosting it.
type NodeGuest struct {
	Node  string
	Guest protocol.Guest
}

// NodeStorage is a storage pool; Node is "" for shared storages, which are
// reported once with their shared reference.
type NodeStorage struct {
	Node string
	Pool protocol.StoragePool
}

// GuestCounters are the raw live values of a guest as read from
// /cluster/resources. Byte counters are cumulative since the guest started.
type GuestCounters struct {
	Ref         string
	Node        string
	State       string
	CPUFraction float64 // 0..1 of CPUs
	CPUs        int
	Mem         uint64
	MaxMem      uint64
	NetIn       uint64
	NetOut      uint64
	DiskRead    uint64
	DiskWrite   uint64
	Uptime      uint64 // seconds
}

// Discover collects nodes, guests, storage and live counters. Failures of the
// listing calls (version, cluster status, nodes, guests) return an error;
// per-guest failures (config, IPs) and per-node storage failures only reduce
// the details and are reported in Snapshot.Warnings / StorageComplete.
func Discover(ctx context.Context, c *Client, opts DiscoverOptions) (*Snapshot, error) {
	if c == nil {
		return nil, errors.New("proxmox: discover: nil client")
	}
	opts = opts.withDefaults()
	if opts.Node != "" && !opts.LocalOnly {
		if err := validateNode(opts.Node); err != nil {
			return nil, err
		}
	}

	ver, err := c.Version(ctx)
	if err != nil {
		return nil, err
	}
	status, err := c.ClusterStatus(ctx)
	if err != nil {
		return nil, err
	}
	clusterName, localNode := summarizeClusterStatus(status)
	nodes, err := c.Nodes(ctx)
	if err != nil {
		return nil, err
	}
	if len(nodes) == 0 {
		// Proxmox filters listings by permission instead of failing: an empty
		// list means a misconfigured token, never a node-less cluster.
		return nil, errors.New("proxmox: discover: no node visible to this token (missing Sys.Audit?)")
	}
	clusterID, err := clusterIDFor(clusterName, localNode, nodes)
	if err != nil {
		return nil, err
	}
	scope := opts.Node
	if opts.LocalOnly {
		if localNode == "" {
			return nil, errors.New("proxmox: discover: the API did not report a local node")
		}
		scope = localNode
	}
	nodeSnaps, err := buildNodeSnapshots(clusterID, nodes, scope)
	if err != nil {
		return nil, err
	}

	resources, err := c.ClusterResources(ctx, ResourceTypeVM)
	if err != nil {
		return nil, err
	}
	collectedAt := time.Now().UTC()
	guestRes := guestsInScope(resources, scope)

	snap := &Snapshot{
		ClusterID: clusterID, ClusterName: clusterName, Version: ver.Version, LocalNode: localNode,
		Nodes: nodeSnaps, GuestsComplete: true, CollectedAt: collectedAt,
		Warnings: []string{},
	}
	storage := collectStorage(ctx, c, clusterID, nodeSnaps)
	snap.Storage = storage.pools
	snap.Warnings = append(snap.Warnings, storage.warnings...)

	guests, warnings, allDetails := collectGuests(ctx, c, clusterID, guestRes, storage.index, offlineNodes(nodeSnaps), opts)
	snap.Guests = guests
	snap.Warnings = append(snap.Warnings, warnings...)
	snap.StorageComplete = storage.complete && allDetails
	snap.Live = buildLiveCounters(clusterID, guestRes)

	// A cancelled parent context means details were silently skipped: do not
	// hand out a snapshot that looks complete.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return snap, nil
}

// clusterIDFor derives the reference cluster id. A standalone node needs its
// own name: the local node, or the only node listed.
func clusterIDFor(clusterName, localNode string, nodes []Node) (string, error) {
	if clusterName != "" {
		return protocol.ProxmoxClusterID(clusterName, ""), nil
	}
	node := localNode
	if node == "" && len(nodes) == 1 {
		node = nodes[0].Name
	}
	if node == "" {
		return "", errors.New("proxmox: discover: cannot determine the standalone node name")
	}
	return protocol.ProxmoxClusterID("", node), nil
}

// buildNodeSnapshots converts nodes (restricted to scope when set).
func buildNodeSnapshots(clusterID string, nodes []Node, scope string) ([]NodeSnapshot, error) {
	out := make([]NodeSnapshot, 0, len(nodes))
	for _, n := range nodes {
		if scope != "" && n.Name != scope {
			continue
		}
		out = append(out, NodeSnapshot{
			Name: n.Name, Ref: protocol.ProxmoxNodeRef(clusterID, n.Name), Online: n.Online(),
			CPUs: n.MaxCPU, MemoryTotal: n.MaxMem, MemoryUsed: n.Mem, Uptime: n.Uptime,
		})
	}
	if scope != "" && len(out) == 0 {
		return nil, fmt.Errorf("proxmox: discover: node %q not found", scope)
	}
	return out, nil
}

// offlineNodes returns the set of nodes that are not online.
func offlineNodes(nodes []NodeSnapshot) map[string]bool {
	out := map[string]bool{}
	for _, n := range nodes {
		if !n.Online {
			out[n.Name] = true
		}
	}
	return out
}

// guestsInScope keeps qemu/lxc resources of the scoped node, sorted by vmid.
func guestsInScope(resources []Resource, scope string) []Resource {
	out := make([]Resource, 0, len(resources))
	for _, r := range resources {
		if !r.IsGuest() || r.VMID <= 0 || (scope != "" && r.Node != scope) {
			continue
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].VMID < out[j].VMID })
	return out
}

// buildLiveCounters extracts the live counters of non-template guests.
func buildLiveCounters(clusterID string, guests []Resource) []GuestCounters {
	out := make([]GuestCounters, 0, len(guests))
	for _, r := range guests {
		if r.Template {
			continue
		}
		out = append(out, GuestCounters{
			Ref: protocol.ProxmoxGuestRef(clusterID, r.Type, r.VMID), Node: r.Node, State: r.Status,
			CPUFraction: r.CPU, CPUs: vcpus(r.MaxCPU), Mem: r.Mem, MaxMem: r.MaxMem,
			NetIn: r.NetIn, NetOut: r.NetOut, DiskRead: r.DiskRead, DiskWrite: r.DiskWrite, Uptime: r.Uptime,
		})
	}
	return out
}
