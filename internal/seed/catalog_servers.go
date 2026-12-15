package seed

import "time"

// locationSpec is a site of the demo organisation.
type locationSpec struct {
	key, name, kind, provider, address, city, country, notes string
	ageDays                                                  int
}

var locationCatalog = []locationSpec{
	{key: "par", name: "Paris DC", kind: "datacenter", provider: "Hexaplex Hosting",
		address: "7 rue des Serveurs, 93200 Saint-Denis", city: "Paris", country: "FR", ageDays: 820,
		notes: "Rented dedicated servers in hall PAR-2. Provider anti-DDoS on every public IP, failover blocks routed per server."},
	{key: "fra", name: "Frankfurt Colo", kind: "colocation", provider: "MainLink Colocation",
		address: "Hanauer Landstraße 300, 60314 Frankfurt am Main", city: "Frankfurt", country: "DE", ageDays: 540,
		notes: "Half rack (21U), A+B power, 2 × 10 Gbps blended transit. Hosts the customer VPS/VDS platform."},
	{key: "home", name: "Home Lab", kind: "homelab", provider: "",
		address: "", city: "Lyon", country: "FR", ageDays: 1300,
		notes: "Basement rack, 1 Gbps FTTH, reachable from the datacenters through WireGuard (vpn-01)."},
}

// serverSpec is a physical server of the catalog.
type serverSpec struct {
	min                       Size
	name, site, subtype, role string
	hypervisor, cluster       string // cluster "" = standalone Proxmox node
	cpu                       string
	cores, threads, memGiB    int
	disks                     []int // GiB
	nicMbps, capacityMbps     int
	pub4, priv4, pub6         string
	costCents                 int
	platform, version, kernel string
	arch                      string
	agent, docker, zfs        bool
	offline                   time.Duration
	maintenance               bool
	tags                      []string
	description               string
	ageDays                   int
	ipmi                      bool
}

const (
	pveKernel  = "6.8.12-2-pve"
	pveVersion = "8.2.7"
)

var serverCatalog = []serverSpec{
	// Paris: rented dedicated servers, a Proxmox cluster with Ceph.
	{min: SizeSmall, name: "pve-par-01", site: "par", subtype: "dedicated", role: "hypervisor", hypervisor: "proxmox", cluster: "par-pve",
		cpu: "AMD EPYC 7443P 24-Core Processor", cores: 24, threads: 48, memGiB: 256, disks: []int{1920, 1920, 3840, 3840},
		nicMbps: 10000, capacityMbps: 10000, pub4: "203.0.113.11", priv4: "10.10.0.11", pub6: "2001:db8:10::11", costCents: 32900,
		platform: "debian", version: "12.7", kernel: pveKernel, agent: true, ipmi: true, ageDays: 640,
		tags: []string{"proxmox", "prod", "ceph"}, description: "Proxmox VE node 1 of the Paris cluster (Ceph OSD host)."},
	{min: SizeMedium, name: "pve-par-02", site: "par", subtype: "dedicated", role: "hypervisor", hypervisor: "proxmox", cluster: "par-pve",
		cpu: "AMD EPYC 7443P 24-Core Processor", cores: 24, threads: 48, memGiB: 256, disks: []int{1920, 1920, 3840, 3840},
		nicMbps: 10000, capacityMbps: 10000, pub4: "203.0.113.12", priv4: "10.10.0.12", pub6: "2001:db8:10::12", costCents: 32900,
		platform: "debian", version: "12.7", kernel: pveKernel, agent: true, ipmi: true, ageDays: 640,
		tags: []string{"proxmox", "prod", "ceph"}, description: "Proxmox VE node 2 of the Paris cluster (Ceph OSD host)."},
	{min: SizeMedium, name: "pve-par-03", site: "par", subtype: "dedicated", role: "hypervisor", hypervisor: "proxmox", cluster: "par-pve",
		cpu: "AMD EPYC 7313P 16-Core Processor", cores: 16, threads: 32, memGiB: 128, disks: []int{960, 960, 3840, 3840},
		nicMbps: 10000, capacityMbps: 1000, pub4: "203.0.113.13", priv4: "10.10.0.13", pub6: "2001:db8:10::13", costCents: 21900,
		platform: "debian", version: "12.7", kernel: pveKernel, agent: true, ipmi: true, ageDays: 410,
		tags: []string{"proxmox", "prod", "ceph"}, description: "Proxmox VE node 3 of the Paris cluster (Ceph OSD host)."},
	{min: SizeSmall, name: "edge-par-01", site: "par", subtype: "dedicated", role: "edge",
		cpu: "Intel(R) Xeon(R) E-2388G CPU @ 3.20GHz", cores: 8, threads: 16, memGiB: 64, disks: []int{960, 960},
		nicMbps: 10000, capacityMbps: 10000, pub4: "203.0.113.10", priv4: "10.10.0.10", pub6: "2001:db8:10::10", costCents: 11900,
		platform: "debian", version: "12.7", kernel: "6.1.0-25-amd64", agent: true, docker: true, ipmi: true, ageDays: 380,
		tags: []string{"edge", "prod", "docker"}, description: "Edge reverse proxy (Traefik + HAProxy) in front of the web tier."},
	{min: SizeSmall, name: "pbs-par-01", site: "par", subtype: "backup", role: "backup",
		cpu: "Intel(R) Xeon(R) E-2276G CPU @ 3.80GHz", cores: 6, threads: 12, memGiB: 64, disks: []int{16000, 16000, 16000, 16000},
		nicMbps: 1000, capacityMbps: 1000, pub4: "203.0.113.20", priv4: "10.10.0.20", pub6: "2001:db8:10::20", costCents: 8900,
		platform: "debian", version: "12.7", kernel: "6.8.12-1-pve", agent: true, zfs: true, ipmi: true, ageDays: 600,
		tags: []string{"backup", "pbs"}, description: "Proxmox Backup Server, datastore 'main' on a 4 × 16 TB RAIDZ1."},

	// Frankfurt: owned hardware in colocation, customer VPS/VDS platform.
	{min: SizeMedium, name: "pve-fra-01", site: "fra", subtype: "baremetal", role: "hypervisor", hypervisor: "proxmox",
		cpu: "AMD EPYC 9254 24-Core Processor", cores: 24, threads: 48, memGiB: 384, disks: []int{3840, 3840, 3840, 3840},
		nicMbps: 25000, capacityMbps: 10000, pub4: "198.51.100.33", priv4: "10.20.0.11", pub6: "2001:db8:20::11", costCents: 14500,
		platform: "debian", version: "12.7", kernel: pveKernel, agent: true, ipmi: true, ageDays: 300,
		tags: []string{"proxmox", "prod"}, description: "Standalone Proxmox VE node (ZFS mirror of NVMe)."},
	{min: SizeSmall, name: "kvm-fra-01", site: "fra", subtype: "baremetal", role: "vps-host", hypervisor: "kvm",
		cpu: "Intel(R) Xeon(R) Gold 6338 CPU @ 2.00GHz", cores: 32, threads: 64, memGiB: 512, disks: []int{1920, 1920, 1920, 1920, 1920, 1920},
		nicMbps: 10000, capacityMbps: 10000, pub4: "198.51.100.34", priv4: "10.20.0.12", pub6: "2001:db8:20::12", costCents: 16000,
		platform: "ubuntu", version: "24.04", kernel: "6.8.0-45-generic", agent: true, ipmi: true, ageDays: 520,
		tags: []string{"kvm", "vps", "customers"}, description: "libvirt/KVM host for customer VPS (LVM thick volumes)."},
	{min: SizeMedium, name: "kvm-fra-02", site: "fra", subtype: "baremetal", role: "vps-host", hypervisor: "kvm",
		cpu: "AMD EPYC 7543 32-Core Processor", cores: 32, threads: 64, memGiB: 512, disks: []int{3840, 3840, 3840},
		nicMbps: 10000, capacityMbps: 10000, pub4: "198.51.100.35", priv4: "10.20.0.13", pub6: "2001:db8:20::13", costCents: 16000,
		platform: "ubuntu", version: "24.04", kernel: "6.8.0-45-generic", agent: true, ipmi: true, ageDays: 210,
		tags: []string{"kvm", "vds", "customers"}, description: "libvirt/KVM host for customer VDS (dedicated cores, NVMe thin pool)."},
	{min: SizeMedium, name: "db-fra-01", site: "fra", subtype: "baremetal", role: "dbtools",
		cpu: "Intel(R) Xeon(R) Gold 6342 CPU @ 2.80GHz", cores: 24, threads: 48, memGiB: 512, disks: []int{3840, 3840, 3840, 3840},
		nicMbps: 25000, capacityMbps: 10000, pub4: "198.51.100.36", priv4: "10.20.0.14", pub6: "2001:db8:20::14", costCents: 15500,
		platform: "debian", version: "12.7", kernel: "6.1.0-25-amd64", agent: true, docker: true, zfs: true, ipmi: true, ageDays: 450,
		tags: []string{"db", "postgres", "prod"}, description: "Bare-metal PostgreSQL 16 for the analytics platform (ZFS pool pgdata)."},

	// Home lab.
	{min: SizeSmall, name: "pve-home-01", site: "home", subtype: "baremetal", role: "homelab", hypervisor: "proxmox",
		cpu: "12th Gen Intel(R) Core(TM) i7-12700", cores: 12, threads: 20, memGiB: 64, disks: []int{2000},
		nicMbps: 2500, capacityMbps: 1000, priv4: "10.30.0.10",
		platform: "debian", version: "12.7", kernel: pveKernel, agent: true, ageDays: 900,
		tags: []string{"proxmox", "homelab"}, description: "Home Proxmox node (Minisforum MS-01)."},
	{min: SizeSmall, name: "nas-01", site: "home", subtype: "nas", role: "nas",
		cpu: "AMD Ryzen 5 PRO 4650G with Radeon Graphics", cores: 6, threads: 12, memGiB: 64, disks: []int{12000, 12000, 12000, 12000, 12000, 12000},
		nicMbps: 10000, priv4: "10.30.0.20",
		platform: "debian", version: "12", kernel: "6.6.44-production+truenas", agent: true, docker: true, zfs: true, ageDays: 1100,
		tags: []string{"nas", "homelab", "zfs"}, description: "TrueNAS SCALE, RAIDZ2 pool 'tank' (photos, media, Proxmox backups)."},
	{min: SizeMedium, name: "rpi-01", site: "home", subtype: "other", role: "iot",
		cpu: "Cortex-A76", cores: 4, threads: 4, memGiB: 8, disks: []int{256},
		nicMbps: 1000, priv4: "10.30.0.30", arch: "arm64",
		platform: "debian", version: "12.7", kernel: "6.6.51+rpt-rpi-2712", agent: true, docker: true, ageDays: 260,
		offline: 51 * time.Hour, tags: []string{"homelab", "iot", "arm64"}, description: "Raspberry Pi 5: MQTT, Zigbee2MQTT and Node-RED."},
}
