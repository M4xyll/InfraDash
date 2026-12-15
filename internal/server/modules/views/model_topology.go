package views

import "time"

// Topology node types (docs/api.md §9 TopoNodeType).
const (
	nodeInternet     = "internet"
	nodeLocation     = "location"
	nodeServer       = "server"
	nodeVM           = "vm"
	nodeContainer    = "container"
	nodeBackupTarget = "backup_target"
	nodeStoragePool  = "storage_pool"
)

// Topology edge types (docs/api.md §9 TopoEdge.type).
const (
	edgeContains = "contains"
	edgeHosts    = "hosts"
	edgeUplink   = "uplink"
	edgeBackup   = "backup"
	edgeStorage  = "storage"
)

// internetID is the id of the single internet node.
const internetID = "internet"

// TopoNodeData is the enrichment bag of a node. Its keys are optional in the
// contract ("subtype?: string"...) and depend on the node type, so keys that
// do not apply are omitted rather than null (web/src/api/types/topology.ts
// types them as optional, not nullable). omitzero keeps present zero values
// (rx_bps: 0, tags: []).
type TopoNodeData struct {
	Subtype       *string  `json:"subtype,omitzero"`
	PrimaryIP     *string  `json:"primary_ip,omitzero"`
	RxBps         *int64   `json:"rx_bps,omitzero"`
	TxBps         *int64   `json:"tx_bps,omitzero"`
	CPUPct        *float64 `json:"cpu_pct,omitzero"`
	MemPct        *float64 `json:"mem_pct,omitzero"`
	CapacityMbps  *int64   `json:"capacity_mbps,omitzero"`
	UsagePct      *float64 `json:"usage_pct,omitzero"`
	ChildrenCount *int     `json:"children_count,omitzero"`
	AgentOnline   *bool    `json:"agent_online,omitzero"`
	Tags          []string `json:"tags,omitzero"`
}

// TopoNode is a node of the topology graph.
type TopoNode struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	RefID    *string      `json:"ref_id"`
	Label    string       `json:"label"`
	Sublabel string       `json:"sublabel"`
	Status   *string      `json:"status"`
	Parent   *string      `json:"parent"`
	Data     TopoNodeData `json:"data"`
}

// TopoEdgeData carries the traffic of uplink/hosts edges when known.
type TopoEdgeData struct {
	RxBps *int64 `json:"rx_bps,omitzero"`
	TxBps *int64 `json:"tx_bps,omitzero"`
}

// TopoEdge is an edge of the topology graph.
type TopoEdge struct {
	ID     string       `json:"id"`
	Source string       `json:"source"`
	Target string       `json:"target"`
	Type   string       `json:"type"`
	Data   TopoEdgeData `json:"data"`
}

// TopologyGraph is the response of GET /topology/graph.
type TopologyGraph struct {
	Nodes       []TopoNode `json:"nodes"`
	Edges       []TopoEdge `json:"edges"`
	GeneratedAt time.Time  `json:"generated_at"`
}

// --- rows loaded for the graph (repo_topology.go) ---------------------------

// graphAsset is an asset row with its precomputed decorations.
type graphAsset struct {
	ID            string
	Kind          string
	Subtype       string
	ParentID      *string
	LocationID    *string
	Name          string
	Hostname      string
	Image         string
	Tags          []string
	Status        string
	CapacityMbps  *int64
	ChildrenCount int
	AgentOnline   *bool // nil = no agent attached
	PrimaryIP     *string
}

// graphLocation is a location row.
type graphLocation struct {
	ID          string
	Name        string
	Kind        string
	City        string
	CountryCode string
}

// graphBackupTarget is a backup target row.
type graphBackupTarget struct {
	ID         string
	Name       string
	Type       string
	Provider   string
	LocationID *string
	TotalBytes int64
	UsedBytes  int64
}

// graphBackupLink is a distinct (protected asset, backup target) pair taken
// from backup_jobs.
type graphBackupLink struct {
	AssetID  string
	TargetID string
}

// graphPool is a storage pool: attached to its host asset, or (shared
// storages, NAS/SAN) to no asset, then placed in its location.
type graphPool struct {
	ID         string
	Name       string
	Type       string
	AssetID    *string
	LocationID *string
	TotalBytes int64
	UsedBytes  int64
}

// graphPoolLink is a distinct (consuming asset, pool) pair taken from the
// allocations on a pool that has no host asset (e.g. VM disks on a shared
// Ceph storage): without it such pools would float unconnected.
type graphPoolLink struct {
	AssetID string
	PoolID  string
}

// graphInput is everything the pure graph builder needs.
type graphInput struct {
	Assets        []graphAsset
	Locations     []graphLocation
	BackupTargets []graphBackupTarget
	BackupLinks   []graphBackupLink
	Pools         []graphPool
	PoolLinks     []graphPoolLink
}

// graphOptions are the query options of GET /topology/graph.
type graphOptions struct {
	Containers bool
	Backups    bool
	Storage    bool
	LocationID string // "" = every location
}
