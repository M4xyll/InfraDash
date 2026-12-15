package proxmox

import "net/netip"

// VersionInfo is the answer of GET /version.
type VersionInfo struct {
	Version string // pve-manager version, e.g. "8.3.2"
	Release string // major.minor, e.g. "8.3"
	RepoID  string // git commit of pve-manager
}

// ClusterStatusEntry is one item of GET /cluster/status: either the cluster
// itself (Type "cluster", only when clustered) or a node (Type "node").
type ClusterStatusEntry struct {
	Type    string // "cluster" | "node"
	ID      string // "cluster" | "node/<name>"
	Name    string // cluster or node name
	IP      string // node address (nodes only)
	NodeID  int    // corosync node id (nodes only; 0 when standalone)
	Local   bool   // node serving this API request
	Online  bool   // node is part of the quorate partition
	Quorate bool   // cluster has quorum (cluster entry only)
	Nodes   int    // node count (cluster entry only)
	Version int    // cluster config version (cluster entry only)
}

// Node is one item of GET /nodes.
type Node struct {
	Name           string
	Status         string // "online" | "offline" | "unknown"
	CPU            float64
	MaxCPU         int
	Mem            uint64
	MaxMem         uint64
	Disk           uint64
	MaxDisk        uint64
	Uptime         uint64 // seconds
	SSLFingerprint string // fingerprint of the node certificate (as reported)
}

// Online reports whether the node is reachable by the cluster.
func (n Node) Online() bool { return n.Status == "online" }

// Resource is one item of GET /cluster/resources. Fields not relevant to the
// resource Type are zero. Counters (NetIn, NetOut, DiskRead, DiskWrite) are
// cumulative byte counts since the guest process started.
type Resource struct {
	ID       string // "qemu/100", "lxc/200", "node/pve1", "storage/pve1/local"
	Type     string // "qemu" | "lxc" | "node" | "storage" | "sdn" | "pool" ...
	Node     string
	VMID     int
	Name     string
	Status   string // guests: running|stopped|paused|unknown; nodes: online|offline; storage: available|unknown
	Template bool
	Tags     []string
	Pool     string
	HAState  string
	Lock     string

	CPU       float64 // guests: fraction of MaxCPU in use (0..1)
	MaxCPU    float64 // guests: vCPUs (may be fractional with an LXC cpulimit)
	Mem       uint64
	MaxMem    uint64
	Disk      uint64
	MaxDisk   uint64
	NetIn     uint64
	NetOut    uint64
	DiskRead  uint64
	DiskWrite uint64
	Uptime    uint64 // seconds

	Storage    string   // storage entries: storage id
	PluginType string   // storage entries: dir, lvmthin, rbd...
	Content    []string // storage entries: images, rootdir, backup...
	Shared     bool     // storage entries
}

// IsGuest reports whether the resource is a VM or a container.
func (r Resource) IsGuest() bool { return r.Type == GuestTypeQemu || r.Type == GuestTypeLXC }

// NodeStatus is the answer of GET /nodes/{node}/status (subset).
type NodeStatus struct {
	Uptime        uint64     // seconds
	CPU           float64    // fraction (0..1) of all CPUs in use
	IOWait        float64    // fraction
	LoadAvg       [3]float64 // 1, 5, 15 minutes
	KernelVersion string     // e.g. "Linux 6.8.12-4-pve #1 SMP ..."
	PVEVersion    string     // e.g. "pve-manager/8.3.0/c1689ccb1065a83b"
	CPUInfo       CPUInfo
	Memory        MemoryUsage
	Swap          MemoryUsage
	RootFS        DiskUsage
}

// CPUInfo describes the node processors.
type CPUInfo struct {
	Model   string
	CPUs    int // logical CPUs
	Cores   int // cores per socket
	Sockets int
	MHz     float64
}

// MemoryUsage is a total/used/free triple in bytes.
type MemoryUsage struct {
	Total uint64
	Used  uint64
	Free  uint64
}

// DiskUsage is a total/used/available triple in bytes.
type DiskUsage struct {
	Total uint64
	Used  uint64
	Avail uint64
}

// StorageStatus is one item of GET /nodes/{node}/storage.
type StorageStatus struct {
	Storage string   // storage id
	Type    string   // Proxmox plugin type: dir, lvm, lvmthin, zfspool, rbd, nfs...
	Total   uint64   // bytes (0 when inactive)
	Used    uint64   // bytes
	Avail   uint64   // bytes
	Shared  bool     // same content on every node (NFS, Ceph...)
	Enabled bool     // enabled in storage.cfg
	Active  bool     // currently usable on this node
	Content []string // images, rootdir, backup, iso, vztmpl, snippets, import
}

// GuestInterface is a network interface seen inside a guest (QEMU guest agent
// or LXC). Addresses keep their prefix length; filtering is left to callers.
type GuestInterface struct {
	Name      string
	MAC       string // lower-case colon form, "" when unknown or all zeros
	Addresses []netip.Prefix
}
