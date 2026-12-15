package seed

import "time"

// Plan is the complete demo dataset. Every entity has a stable Key used to
// link entities together and to find them again on the server; times are
// offsets relative to "now" so a plan is independent of when it is applied.
type Plan struct {
	Seed       uint64
	Size       Size
	Domain     string // DNS zone of the demo organisation
	Locations  []Location
	Servers    []Server
	VMs        []VM
	Containers []Container
	Subnets    []Subnet
	Addresses  []Address
	Pools      []Pool
	Allocs     []Allocation // manual allocations (discovered ones come from VM disks)
	Targets    []BackupTarget
	Jobs       []BackupJob
	Monitors   []Monitor
	Attacks    []Attack
	Users      []User
}

// Location is a site.
type Location struct {
	Key, Name, Kind, Provider, Address, City, Country, Notes string
	Age                                                      time.Duration // created this long ago
}

// AgentSpec describes the fake agent of a server or VM.
type AgentSpec struct {
	Enabled bool
	// OfflineFor > 0: the agent stopped reporting this long ago (its last
	// report is backdated and live mode skips it).
	OfflineFor time.Duration
	Docker     bool
	ZFS        bool
}

// NIC is a network interface reported by an agent.
type NIC struct {
	Name      string
	MAC       string
	Addresses []string // CIDR notation
	SpeedMbps int
	Uplink    bool
	Virtual   bool
}

// Filesystem is a mounted filesystem reported by an agent.
type Filesystem struct {
	Mountpoint, Device, FSType string
	Total                      int64
	UsedFrac                   float64
}

// PVENode identifies a Proxmox VE node.
type PVENode struct {
	ClusterID, Node, Version string
}

// Host carries what servers and VMs with an agent have in common.
type Host struct {
	Key, Name, Hostname                     string
	Platform, PlatformVersion, Kernel, Arch string
	MachineID                               string
	BootAgo                                 time.Duration
	Agent                                   AgentSpec
	NICs                                    []NIC
	Filesystems                             []Filesystem
	Load                                    LoadProfile
}

// Server is a physical machine (kind server).
type Server struct {
	Host
	Location         string // location key
	Subtype          string // dedicated|baremetal|nas|backup|other
	Description      string
	Tags             []string
	Provider         string
	OS               string
	CPUModel         string
	Cores, Threads   int
	MemoryBytes      int64
	DiskBytes        int64
	CapacityMbps     int
	Hypervisor       string // proxmox|kvm|""
	MonthlyCostCents int
	Currency         string
	ManagementURL    string
	Attributes       map[string]string
	Maintenance      bool
	Proxmox          *PVENode
	Age              time.Duration
}

// Disk is a virtual disk of a Proxmox guest.
type Disk struct {
	Name   string // scsi0, rootfs...
	Pool   string // pool key
	Volume string // <storage>:vm-<vmid>-disk-<n>
	Size   int64
	Ref    string // pve:<cluster>:disk:<volid>
}

// VM is a virtual machine or LXC container (kind vm). Discovered VMs are
// created by their hypervisor's agent inventory; the others through the API.
type VM struct {
	Host
	Parent      string // server key
	Subtype     string // vm|lxc (discovered) or vps|vds (manual)
	Discovered  bool
	GuestType   string // qemu|lxc (discovered)
	VMID        int
	Ref         string // Proxmox guest reference (discovered)
	State       string // running|stopped
	CPUs        int
	MemoryBytes int64
	DiskBytes   int64
	OSType      string // Proxmox ostype (discovered)
	OS          string
	Tags        []string
	Description string
	MACs        []string
	IPs         []string // addresses without mask (guest agent view)
	Disks       []Disk
	Maintenance bool
	Role        string
	CostCents   int // manual VPS/VDS sold to customers
	Customer    string
	Age         time.Duration
}

// Running reports whether the guest runs (and therefore reports metrics).
func (v *VM) Running() bool { return v.State == "running" }

// Container is a Docker container reported by the agent of its host.
type Container struct {
	Key, Name, Host string // host: server or VM key
	Image, State    string
	ID              string // 64 hex characters
	Ports           []string
	CPU             float64 // typical CPU percent (one core = 100)
	MemBytes        int64
	NetBps          int64 // typical traffic
	Age             time.Duration
}

// Subnet is an IPAM subnet.
type Subnet struct {
	Key, CIDR, Name, Description string
	Location                     string // location key
	RoutedTo                     string // server key
	VLAN                         int
	Gateway                      string
	DNS                          []string
	Public                       bool
	Tags                         []string
}

// Address sources.
const (
	SourceManual = "manual" // created through the IPAM API
	SourceAgent  = "agent"  // reported by an agent inventory
)

// Address is an IPAM address. Manual ones are created through the API (with
// the allocate endpoint when Allocate is set), agent ones appear through the
// inventories and are listed for coherence checks.
type Address struct {
	IP, Subnet    string // subnet key
	Status        string // assigned|reserved|dhcp
	Asset         string // server or VM key
	Iface, MAC    string
	DNSName       string
	Description   string
	Primary       bool
	Source        string
	Allocate      bool
	ReservedUntil time.Duration // from now, 0 = none
}

// Pool is a storage pool. Discovered pools (Ref set) come from inventories.
type Pool struct {
	Key, Name, Type string
	Host            string // server key; "" for shared Proxmox storages
	Reporters       []string
	Location        string
	Total, Used     int64
	Shared          bool
	Content         []string
	Source          string // proxmox|agent|manual
	Ref             string // reported external reference (before namespacing)
	Notes           string
}

// Allocation is a manual storage allocation.
type Allocation struct {
	Pool, Asset, Name string
	Size              int64
	Notes             string
}

// BackupTarget is a backup destination.
type BackupTarget struct {
	Key, Name, Type, Asset, Location string
	Provider, Endpoint               string
	CapacitySource, Mountpoint       string
	Total, Used                      int64
	Warn                             int
	Notes                            string
}

// BackupJob is a backup job with its last run.
type BackupJob struct {
	Key, Target, Asset, Name string
	Schedule, Retention      string
	Enabled                  bool
	LastStatus               string // "" = never ran
	LastSize                 int64
	LastMessage              string
	LastRunAgo               time.Duration
}

// Window is a time span relative to now: [now-Ago, now-Ago+Dur).
type Window struct {
	Ago, Dur time.Duration
}

// Simulated service kinds (live mode).
const (
	SimNone  = ""
	SimTCP   = "tcp"
	SimHTTP  = "http"
	SimHTTPS = "https"
)

// Monitor is an active check. Its target points at a loopback address that
// live mode serves (Sim*), so checks succeed without touching anything
// outside the demo host; DownForever monitors point at an address nobody
// answers on.
type Monitor struct {
	Key, Name, Asset, Type, Target string
	Port                           int
	Interval                       int // seconds
	Timeout                        int // ms
	Threshold                      int
	Method, Expected, Keyword      string
	VerifyTLS                      bool
	Sim                            string
	SimAddr                        string // host:port served in live mode
	SimPath                        string
	BaseLatency                    float64 // ms
	Outages                        []Window
	DownFor                        time.Duration // > 0: down since then (and forever)
	FailError                      string
	Flap                           *Flap // live mode outage schedule
}

// Flap makes a simulated service fail for Down every Every (live mode).
type Flap struct {
	Every, Down, Offset time.Duration
}

// Attack is a DDoS attack sent through the signed webhook.
type Attack struct {
	ID, IP, Vector   string
	PeakBps, PeakPps int64
	StartAgo, Dur    time.Duration
	Active           bool
}

// User is an extra demo account.
type User struct {
	Username, Email, DisplayName, Role string
}
