// Package protocol defines the wire format between infradash-agent and the
// InfraDash server. It is shared by both binaries so they can never drift.
//
// Transport: JSON over HTTPS, agent → server only (agents never listen).
// See docs/agent-protocol.md for the full specification.
package protocol

import "time"

// Version is the current protocol version. The server accepts reports from
// agents with ProtocolVersion in [MinSupportedVersion, Version].
const (
	Version             = 1
	MinSupportedVersion = 1
)

// Endpoint paths (relative to the server base URL).
const (
	PathEnroll    = "/api/agent/v1/enroll"
	PathReport    = "/api/agent/v1/report"
	PathVersion   = "/api/agent/v1/version"
	PathUpdate    = "/api/agent/v1/update"                 // + ?os=&arch= (GET, bearer agent token)
	PathDownload  = "/api/agent/v1/download"               // + /{os}/{arch}/{binary}
	PathChecksums = "/api/agent/v1/download/checksums.txt" // sha256sum format
	PathInstall   = "/install.sh"
)

// ArtifactName is the file name of a distributed binary in the server's dist
// directory and in checksums.txt, e.g. "linux-amd64-infradash-agent".
func ArtifactName(goos, goarch, binary string) string {
	return goos + "-" + goarch + "-" + binary
}

// Token prefixes. Tokens are "<prefix>" + 40 base62 characters.
const (
	EnrollmentTokenPrefix = "ide_"
	AgentTokenPrefix      = "ida_"
)

// Limits enforced by the server.
const (
	MaxReportBytes       = 4 << 20 // decompressed body size
	MaxUpdateBytes       = 256 << 20
	MaxInterfaces        = 256
	MaxFilesystems       = 256
	MaxGuests            = 2000
	MaxContainers        = 2000
	MaxStoragePools      = 512
	DefaultReportSeconds = 10
	DefaultInventorySecs = 300
)

// Defaults applied when the server does not send a config.
var DefaultConfig = AgentConfig{
	ReportIntervalSeconds:    DefaultReportSeconds,
	InventoryIntervalSeconds: DefaultInventorySecs,
	CollectDocker:            true,
	CollectProxmox:           true,
}

// ---------------------------------------------------------------------------
// Enrollment
// ---------------------------------------------------------------------------

// EnrollRequest is sent once, with a short-lived enrollment token, to obtain a
// long-lived per-agent secret.
type EnrollRequest struct {
	Token           string   `json:"token"` // ide_...
	Name            string   `json:"name"`  // optional asset name (defaults to Host.Hostname)
	AgentVersion    string   `json:"agent_version"`
	ProtocolVersion int      `json:"protocol_version"`
	Host            HostInfo `json:"host"`
	// MACAddresses of physical/virtual NICs, used by the server to link an
	// in-guest agent to a VM discovered through Proxmox.
	MACAddresses []string `json:"mac_addresses"`
	IPAddresses  []string `json:"ip_addresses"` // non-loopback addresses (no mask)
	Capabilities []string `json:"capabilities"` // CapDocker, CapProxmox, CapZFS
}

// EnrollResponse carries the agent secret; it is returned exactly once.
type EnrollResponse struct {
	AgentID    string      `json:"agent_id"`
	AgentToken string      `json:"agent_token"` // ida_...
	AssetID    string      `json:"asset_id"`
	AssetName  string      `json:"asset_name"`
	Config     AgentConfig `json:"config"`
}

// Capabilities advertised by agents.
const (
	CapDocker  = "docker"
	CapProxmox = "proxmox"
	CapPBS     = "pbs" // the host is a Proxmox Backup Server
	CapZFS     = "zfs"
	CapSmart   = "smart" // smartctl is available: disk health is reported
)

// UpdateInfo is the answer of GET /api/agent/v1/update: the agent build the
// server distributes for one platform. DownloadURL points at the public
// download route; SHA256 is the digest of that exact file (checksums.txt).
type UpdateInfo struct {
	Version         string `json:"version"`
	ProtocolVersion int    `json:"protocol_version"`
	DownloadURL     string `json:"download_url"`
	SHA256          string `json:"sha256"`
	Size            int64  `json:"size"`
}

// AgentConfig is server-controlled runtime configuration, returned on enroll and
// on every report so changes made in the UI apply without touching the host.
type AgentConfig struct {
	ReportIntervalSeconds    int  `json:"report_interval_seconds"`    // 5..3600
	InventoryIntervalSeconds int  `json:"inventory_interval_seconds"` // 60..86400
	CollectDocker            bool `json:"collect_docker"`
	CollectProxmox           bool `json:"collect_proxmox"`
}

// ---------------------------------------------------------------------------
// Report (sent every ReportIntervalSeconds, Authorization: Bearer ida_...)
// ---------------------------------------------------------------------------

// Report is the periodic payload. Inventory is optional and only included every
// InventoryIntervalSeconds, on startup, or when the agent detects a change.
type Report struct {
	ProtocolVersion int           `json:"protocol_version"`
	AgentVersion    string        `json:"agent_version"`
	Timestamp       time.Time     `json:"timestamp"` // agent clock (UTC)
	Metrics         HostMetrics   `json:"metrics"`
	Guests          []GuestReport `json:"guests,omitempty"` // live metrics of VMs/LXC/containers
	Inventory       *Inventory    `json:"inventory,omitempty"`
	Capabilities    []string      `json:"capabilities,omitempty"`
	// Disks is the SMART health snapshot of the host's physical disks
	// (refreshed every few minutes, not part of the inventory hash).
	Disks []SmartDisk `json:"disks,omitempty"`
}

// SmartDisk is the SMART health snapshot of one physical disk, collected by
// the agent with smartctl.
type SmartDisk struct {
	Device       string         `json:"device"` // /dev/sda, /dev/nvme0n1
	Model        string         `json:"model,omitempty"`
	Serial       string         `json:"serial,omitempty"`
	Health       string         `json:"health"` // passed|failed|unknown
	TemperatureC *int           `json:"temperature_c,omitempty"`
	PowerOnHours *int64         `json:"power_on_hours,omitempty"`
	LastSelfTest *SmartSelfTest `json:"last_self_test,omitempty"` // newest self-test log entry
}

// SmartSelfTest is one entry of a drive's self-test log.
type SmartSelfTest struct {
	Type         string `json:"type"`   // short|extended|offline|conveyance…
	Status       string `json:"status"` // raw smartctl status text
	PowerOnHours *int64 `json:"power_on_hours,omitempty"`
}

// SmartTestRequest asks the agent to start a SMART self-test on one of its
// disks (carried in ReportResponse). The drive runs the test on its own; the
// result shows up in its self-test log, reported in later reports.
type SmartTestRequest struct {
	ID     string `json:"id"`
	Device string `json:"device"`
	Type   string `json:"type"` // short|long
}

// ReportResponse acknowledges a report and pushes the current config.
type ReportResponse struct {
	Config AgentConfig `json:"config"`
	ServerTime time.Time   `json:"server_time"`
	// RequestInventory asks the agent to include a full inventory in its next report.
	RequestInventory bool                `json:"request_inventory"`
	// SmartTests asks the agent to start SMART self-tests. Each is delivered
	// once; the result is read from the drive's self-test log afterwards.
	SmartTests []SmartTestRequest `json:"smart_tests,omitempty"`
}

// HostMetrics are the live metrics of the host running the agent.
type HostMetrics struct {
	CPUPercent    float64 `json:"cpu_percent"` // 0..100, all cores
	Load1         float64 `json:"load1"`
	Load5         float64 `json:"load5"`
	Load15        float64 `json:"load15"`
	MemoryUsed    uint64  `json:"memory_used"` // bytes (total - available)
	MemoryTotal   uint64  `json:"memory_total"`
	SwapUsed      uint64  `json:"swap_used"`
	SwapTotal     uint64  `json:"swap_total"`
	DiskUsed      uint64  `json:"disk_used"` // sum over local physical filesystems
	DiskTotal     uint64  `json:"disk_total"`
	NetRxBps      uint64  `json:"net_rx_bps"` // uplink interface(s) receive, bits/s
	NetTxBps      uint64  `json:"net_tx_bps"` // uplink interface(s) transmit, bits/s
	UptimeSeconds uint64  `json:"uptime_seconds"`
	Processes     int     `json:"processes"`
	// Interfaces carries per-interface rates (all non-loopback interfaces).
	Interfaces []InterfaceMetrics `json:"interfaces,omitempty"`
}

// InterfaceMetrics are rates computed by the agent from counter deltas.
type InterfaceMetrics struct {
	Name     string `json:"name"`
	RxBps    uint64 `json:"rx_bps"`
	TxBps    uint64 `json:"tx_bps"`
	RxBytes  uint64 `json:"rx_bytes"` // cumulative counters
	TxBytes  uint64 `json:"tx_bytes"`
	IsUplink bool   `json:"is_uplink"`
}

// GuestReport carries live metrics for a VM, LXC or container discovered by the
// agent, identified by ExternalRef (see agent-protocol.md §5).
type GuestReport struct {
	ExternalRef   string  `json:"external_ref"`
	State         string  `json:"state"`       // running|stopped|paused|exited|...
	CPUPercent    float64 `json:"cpu_percent"` // relative to one core: may exceed 100 for containers on multi-core hosts
	MemoryUsed    uint64  `json:"memory_used"`
	MemoryTotal   uint64  `json:"memory_total"`
	NetRxBps      uint64  `json:"net_rx_bps"`
	NetTxBps      uint64  `json:"net_tx_bps"`
	DiskReadBps   uint64  `json:"disk_read_bps"`  // bits/s, like every *_bps field
	DiskWriteBps  uint64  `json:"disk_write_bps"` // bits/s
	UptimeSeconds uint64  `json:"uptime_seconds"`
}

// ---------------------------------------------------------------------------
// Inventory
// ---------------------------------------------------------------------------

// Inventory is the full description of the host and what runs on it. Lists are
// authoritative: anything previously discovered by this agent and absent from the
// latest inventory is reconciled by the server (see agent-protocol.md §6).
type Inventory struct {
	Host         HostInfo       `json:"host"`
	Interfaces   []NetInterface `json:"interfaces"`
	Filesystems  []Filesystem   `json:"filesystems"`
	Hypervisor   string         `json:"hypervisor"` // "proxmox" or ""
	Proxmox      *ProxmoxInfo   `json:"proxmox,omitempty"`
	Guests       []Guest        `json:"guests"`        // VMs / LXC (Proxmox)
	Containers   []Container    `json:"containers"`    // Docker containers on this host
	StoragePools []StoragePool  `json:"storage_pools"` // Proxmox storages, ZFS pools
	// Complete flags tell the server whether each list could be collected; when a
	// collector failed (false), the server must NOT reconcile (delete) that list.
	GuestsComplete     bool `json:"guests_complete"`
	ContainersComplete bool `json:"containers_complete"`
	StorageComplete    bool `json:"storage_complete"`
}

// HostInfo describes the machine running the agent.
type HostInfo struct {
	Hostname           string    `json:"hostname"`
	OS                 string    `json:"os"`               // linux
	Platform           string    `json:"platform"`         // debian, ubuntu, proxmox...
	PlatformVersion    string    `json:"platform_version"` // 12.5
	KernelVersion      string    `json:"kernel_version"`
	Arch               string    `json:"arch"`                // amd64, arm64
	Virtualization     string    `json:"virtualization"`      // kvm, lxc, docker, "" (bare metal)
	VirtualizationRole string    `json:"virtualization_role"` // host | guest | ""
	MachineID          string    `json:"machine_id"`          // /etc/machine-id
	CPUModel           string    `json:"cpu_model"`
	CPUCores           int       `json:"cpu_cores"`   // physical
	CPUThreads         int       `json:"cpu_threads"` // logical
	MemoryTotal        uint64    `json:"memory_total"`
	SwapTotal          uint64    `json:"swap_total"`
	BootTime           time.Time `json:"boot_time"`
	PrimaryIP          string    `json:"primary_ip"` // source address of the default route
}

// NetInterface is a network interface with its addresses.
type NetInterface struct {
	Name      string   `json:"name"`
	MAC       string   `json:"mac"`       // lower-case, colon separated
	Addresses []string `json:"addresses"` // CIDR notation, e.g. "203.0.113.10/24"
	MTU       int      `json:"mtu"`
	SpeedMbps int      `json:"speed_mbps"` // 0 when unknown
	IsUp      bool     `json:"is_up"`
	IsUplink  bool     `json:"is_uplink"`  // carries a default route
	IsVirtual bool     `json:"is_virtual"` // bridge, veth, tap, docker, bond...
}

// Filesystem is a mounted filesystem (pseudo filesystems excluded).
type Filesystem struct {
	Mountpoint string `json:"mountpoint"`
	Device     string `json:"device"`
	FSType     string `json:"fstype"`
	Total      uint64 `json:"total"`
	Used       uint64 `json:"used"`
}

// ProxmoxInfo describes the local Proxmox node.
type ProxmoxInfo struct {
	Version   string `json:"version"`    // pve-manager version
	ClusterID string `json:"cluster_id"` // cluster name, or "standalone-<node>"
	Node      string `json:"node"`       // local node name
}

// Guest is a VM or LXC container running on the local Proxmox node.
type Guest struct {
	ExternalRef  string      `json:"external_ref"` // pve:<cluster_id>:qemu:<vmid> | pve:<cluster_id>:lxc:<vmid>
	Type         string      `json:"type"`         // qemu | lxc
	VMID         int         `json:"vmid"`
	Name         string      `json:"name"`
	State        string      `json:"state"` // running | stopped | paused
	CPUs         int         `json:"cpus"`
	MemoryMax    uint64      `json:"memory_max"`
	DiskMax      uint64      `json:"disk_max"`
	OSType       string      `json:"os_type"`       // l26, win11, debian... (best effort)
	MACAddresses []string    `json:"mac_addresses"` // from guest config netN
	IPAddresses  []string    `json:"ip_addresses"`  // from QEMU guest agent / LXC interfaces (no mask)
	Tags         []string    `json:"tags"`
	Template     bool        `json:"template"`
	Disks        []GuestDisk `json:"disks"`
	// NICs are the configured network cards (netN). The server records them
	// as the interfaces of a VM that has no agent of its own, so a later
	// in-guest agent can be linked by MAC even when the guest never reported
	// an IP (no QEMU guest agent). Optional: older agents only send
	// MACAddresses, and the server ignores unknown fields, so both directions
	// stay compatible within protocol version 1.
	NICs []GuestNIC `json:"nics,omitempty"`
}

// GuestNIC is a network card of a guest as configured on the hypervisor.
type GuestNIC struct {
	Name   string `json:"name"`   // net0, net1...
	MAC    string `json:"mac"`    // lower-case, colon separated
	Bridge string `json:"bridge"` // vmbr0... ("" when unknown)
}

// GuestDisk is a virtual disk/volume of a guest.
type GuestDisk struct {
	ExternalRef string `json:"external_ref"` // pve:<cluster_id>:disk:<volid>
	StorageRef  string `json:"storage_ref"`  // external_ref of the StoragePool
	Name        string `json:"name"`         // scsi0, rootfs, mp0...
	Volume      string `json:"volume"`       // local-lvm:vm-101-disk-0
	SizeBytes   uint64 `json:"size_bytes"`
}

// Container is a Docker/Podman container on the agent host.
type Container struct {
	ExternalRef string    `json:"external_ref"` // docker:<full container id> (stored namespaced by the server)
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Image       string    `json:"image"`
	State       string    `json:"state"`  // running | exited | paused | restarting | created | dead
	Status      string    `json:"status"` // human text, e.g. "Up 3 hours"
	Runtime     string    `json:"runtime"`
	CreatedAt   time.Time `json:"created_at"`
	Ports       []string  `json:"ports"` // "0.0.0.0:443->443/tcp"
	// Labels are intentionally NOT sent: they frequently contain secrets.
}

// StoragePool is a storage backend visible from the host.
type StoragePool struct {
	ExternalRef string   `json:"external_ref"` // pve:<cluster_id>:storage:<node|shared>:<id> | zfs:<pool>
	Name        string   `json:"name"`
	Type        string   `json:"type"` // matches storage_pools.type values
	Total       uint64   `json:"total"`
	Used        uint64   `json:"used"`
	Shared      bool     `json:"shared"`
	Enabled     bool     `json:"enabled"`
	Content     []string `json:"content"`
}

// ErrorResponse is the error body returned by agent endpoints (same shape as the
// public API).
type ErrorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}
