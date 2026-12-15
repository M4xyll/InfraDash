package seed

import (
	"strings"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
)

// NIC vendor prefixes, so MAC addresses look like real hardware.
const (
	macSupermicro = "3c:ec:ef"
	macIntelX710  = "40:a6:b7"
	macMinisforum = "58:47:ca"
	macRaspberry  = "d8:3a:dd"
	macProxmox    = "bc:24:11"
	macKVM        = "52:54:00"
)

// addServer turns a catalog server into a plan server.
func (b *builder) addServer(s *serverSpec) {
	r := newRNG(b.seed, "server:"+s.name)
	arch := s.arch
	if arch == "" {
		arch = "amd64"
	}
	var disk int64
	for _, d := range s.disks {
		disk += gib(float64(d))
	}
	srv := Server{
		Host: Host{
			Key: serverKey(s.name), Name: s.name, Hostname: dnsName(s.name, s.site),
			Platform: s.platform, PlatformVersion: s.version, Kernel: s.kernel, Arch: arch,
			MachineID: r.hex(32), BootAgo: r.duration(3*24*time.Hour, 140*24*time.Hour),
			Agent: AgentSpec{Enabled: s.agent, OfflineFor: s.offline, Docker: s.docker, ZFS: s.zfs},
		},
		Location: s.site, Subtype: s.subtype, Description: s.description, Tags: s.tags,
		Provider: locationProvider(s.site), OS: serverOS(s), CPUModel: s.cpu,
		Cores: s.cores, Threads: s.threads, MemoryBytes: gib(float64(s.memGiB)), DiskBytes: disk,
		CapacityMbps: s.capacityMbps, Hypervisor: s.hypervisor, Maintenance: s.maintenance,
		Age: days(s.ageDays),
	}
	if s.costCents > 0 {
		srv.MonthlyCostCents, srv.Currency = s.costCents, "EUR"
	}
	if s.ipmi {
		srv.ManagementURL = "https://ipmi-" + s.name + "." + s.site + ".oob." + demoDomain + "/"
	}
	srv.Attributes = map[string]string{"rack": rackOf(r, s.site), "serial": "S" + r.hex(9)}
	if s.costCents > 0 {
		srv.Attributes["contract"] = "until " + time.Date(2027, time.Month(r.intn(1, 12)), 1, 0, 0, 0, 0, time.UTC).Format("2006-01")
	}
	if s.hypervisor == "proxmox" {
		cluster := protocol.ProxmoxClusterID(s.cluster, s.name)
		srv.Proxmox = &PVENode{ClusterID: cluster, Node: s.name, Version: pveVersion}
		srv.Attributes["pve_cluster"] = cluster
	}
	srv.NICs = b.serverNICs(r, s)
	srv.Filesystems = serverFilesystems(s)
	b.srvIndex[s.name] = len(b.p.Servers)
	b.p.Servers = append(b.p.Servers, srv)
}

// serverOS is the inventory label of the server OS.
func serverOS(s *serverSpec) string {
	switch {
	case s.hypervisor == "proxmox":
		return "Proxmox VE " + pveVersion
	case s.role == "backup":
		return "Proxmox Backup Server 3.2"
	case s.role == "nas":
		return "TrueNAS SCALE 24.04"
	case s.platform == "ubuntu":
		return "Ubuntu " + s.version + " LTS"
	default:
		return "Debian GNU/Linux " + s.version
	}
}

func locationProvider(site string) string {
	for _, l := range locationCatalog {
		if l.key == site {
			return l.provider
		}
	}
	return ""
}

func rackOf(r rng, site string) string {
	switch site {
	case "home":
		return "basement"
	case "fra":
		return "FRA1-R07 U" + itoa(r.intn(2, 40))
	default:
		return "PAR2-B" + itoa(r.intn(10, 39)) + " U" + itoa(r.intn(2, 40))
	}
}

// serverNICs builds the interfaces of a server: Proxmox nodes carry their
// addresses on bridges, other hosts on their physical ports.
func (b *builder) serverNICs(r rng, s *serverSpec) []NIC {
	vendor := macSupermicro
	switch {
	case s.site == "home" && s.arch == "arm64":
		vendor = macRaspberry
	case s.site == "home":
		vendor = macMinisforum
	case s.nicMbps >= 25000:
		vendor = macIntelX710
	}
	pub := b.withMask(s.pub4, s.pub6)
	priv := b.withMask(s.priv4)
	uplinkAddrs, lanAddrs := pub, priv
	if len(pub) == 0 { // home lab: the LAN is the uplink
		uplinkAddrs, lanAddrs = priv, nil
	}
	mac0, mac1 := r.mac(vendor), r.mac(vendor)
	var nics []NIC
	if s.hypervisor == "proxmox" {
		nics = append(nics,
			NIC{Name: "eno1", MAC: mac0, SpeedMbps: s.nicMbps},
			NIC{Name: "vmbr0", MAC: mac0, Addresses: uplinkAddrs, Uplink: true, Virtual: true})
		if len(lanAddrs) > 0 {
			nics = append(nics,
				NIC{Name: "eno2", MAC: mac1, SpeedMbps: s.nicMbps},
				NIC{Name: "vmbr1", MAC: mac1, Addresses: lanAddrs, Virtual: true})
		}
	} else {
		nics = append(nics, NIC{Name: "eno1", MAC: mac0, Addresses: uplinkAddrs, SpeedMbps: s.nicMbps, Uplink: true})
		if len(lanAddrs) > 0 {
			nics = append(nics, NIC{Name: "eno2", MAC: mac1, Addresses: lanAddrs, SpeedMbps: s.nicMbps})
		}
	}
	if s.cluster != "" && s.priv4 != "" {
		// Ceph public/cluster network on a dedicated 25 GbE port.
		last := s.priv4[strings.LastIndexByte(s.priv4, '.')+1:]
		if ceph := b.withMask("10.10.2." + last); b.subnetOf("10.10.2."+last) != nil {
			nics = append(nics, NIC{Name: "ens1f0", MAC: r.mac(macIntelX710), Addresses: ceph, SpeedMbps: 25000})
		}
	}
	if s.docker {
		nics = append(nics, NIC{Name: "docker0", MAC: r.mac("02:42:ac"), Addresses: []string{"172.17.0.1/16"}, Virtual: true})
	}
	for i := range nics {
		nics[i].Uplink = nics[i].Uplink && len(nics[i].Addresses) > 0
	}
	return nics
}

// serverFilesystems lists the mounted filesystems of a server.
func serverFilesystems(s *serverSpec) []Filesystem {
	root := Filesystem{Mountpoint: "/", Device: "/dev/md0", FSType: "ext4", Total: gib(220), UsedFrac: 0.27}
	switch {
	case s.hypervisor == "proxmox":
		root = Filesystem{Mountpoint: "/", Device: "/dev/mapper/pve-root", FSType: "ext4", Total: gib(96), UsedFrac: 0.21}
	case s.role == "nas":
		return []Filesystem{
			{Mountpoint: "/", Device: "boot-pool/ROOT/24.04.2", FSType: "zfs", Total: gib(210), UsedFrac: 0.04},
			{Mountpoint: "/mnt/tank", Device: "tank", FSType: "zfs", Total: gib(44600), UsedFrac: 0.71},
		}
	case s.role == "backup":
		return []Filesystem{
			{Mountpoint: "/", Device: "/dev/sda2", FSType: "ext4", Total: gib(110), UsedFrac: 0.12},
			{Mountpoint: "/mnt/datastore/main", Device: "datastore/main", FSType: "zfs", Total: gib(44600), UsedFrac: 0.64},
		}
	case s.role == "dbtools":
		return []Filesystem{root, {Mountpoint: "/var/lib/postgresql", Device: "pgdata/pg16", FSType: "zfs", Total: gib(7100), UsedFrac: 0.66}}
	case s.arch == "arm64":
		root = Filesystem{Mountpoint: "/", Device: "/dev/nvme0n1p2", FSType: "ext4", Total: gib(234), UsedFrac: 0.18}
	}
	return []Filesystem{root}
}

// withMask appends the prefix length of the containing catalog subnet to
// each non-empty address ("10.10.0.11" → "10.10.0.11/24").
func (b *builder) withMask(addrs ...string) []string {
	var out []string
	for _, a := range addrs {
		if a == "" {
			continue
		}
		if sn := b.subnetOf(a); sn != nil {
			out = append(out, a+"/"+itoa(prefixBits(sn.cidr)))
		} else {
			out = append(out, a+"/32")
		}
	}
	return out
}
