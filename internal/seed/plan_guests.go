package seed

import (
	"fmt"
	"strings"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
)

// addGuest turns a catalog VM into a plan VM. Proxmox guests get their
// reference, MAC address and disks; VMs with an agent get interfaces and
// filesystems as their in-guest agent would report them.
func (b *builder) addGuest(g *guestSpec) {
	hostIdx, ok := b.srvIndex[g.host]
	if !ok {
		return
	}
	host := &b.p.Servers[hostIdx]
	r := newRNG(b.seed, "vm:"+g.name)
	v := VM{
		Host: Host{
			Key: vmKey(g.name), Name: g.name, Hostname: dnsName(g.name, b.siteOf(g.host)),
			Platform: "ubuntu", PlatformVersion: "24.04", Kernel: "6.8.0-45-generic", Arch: host.Arch,
			MachineID: r.hex(32), BootAgo: r.duration(2*24*time.Hour, 90*24*time.Hour),
			Agent: AgentSpec{Enabled: g.agent, Docker: g.docker},
		},
		Parent: host.Key, Subtype: g.kind, Role: g.role, State: "running",
		CPUs: g.cpus, MemoryBytes: gib(float64(g.memGiB)), DiskBytes: gib(float64(g.diskGiB + g.dataGiB)),
		OS: g.os, Tags: g.tags, Description: g.desc, Maintenance: g.maintenance,
		CostCents: g.costCents, Customer: g.customer, Age: days(g.ageDays),
	}
	if g.stopped {
		v.State = "stopped"
	}
	if strings.HasPrefix(g.os, "Debian") || g.ostype == "debian" {
		v.Platform, v.PlatformVersion, v.Kernel = "debian", "12.7", "6.1.0-25-amd64"
	}
	if g.kind == "qemu" || g.kind == "lxc" {
		b.discoveredGuest(r, host, g, &v)
	} else {
		v.MACs = []string{r.mac(macKVM)}
	}
	if v.Running() {
		v.IPs = nonEmpty(g.priv4, g.pub4, g.pub6)
	}
	if g.agent {
		v.NICs = []NIC{{Name: "eth0", MAC: v.MACs[0], Addresses: b.withMask(g.priv4, g.pub4, g.pub6), SpeedMbps: 10000, Uplink: true}}
		if g.docker {
			v.NICs = append(v.NICs, NIC{Name: "docker0", MAC: r.mac("02:42:ac"), Addresses: []string{"172.17.0.1/16"}, Virtual: true})
		}
		v.Filesystems = []Filesystem{{Mountpoint: "/", Device: "/dev/sda1", FSType: "ext4", Total: gib(float64(g.diskGiB) - 1.5), UsedFrac: r.between(0.22, 0.58)}}
		if g.dataGiB > 0 {
			mount := "/data"
			if g.role == "db" {
				mount = "/var/lib/postgresql"
			}
			v.Filesystems = append(v.Filesystems, Filesystem{Mountpoint: mount, Device: "/dev/sdb1", FSType: "xfs",
				Total: gib(float64(g.dataGiB)), UsedFrac: r.between(0.35, 0.72)})
		}
	}
	b.vmIndex[g.name] = len(b.p.VMs)
	b.p.VMs = append(b.p.VMs, v)
}

// discoveredGuest fills the Proxmox identity of a guest: reference, OS type,
// MAC of net0 and disks on the node's storages.
func (b *builder) discoveredGuest(r rng, host *Server, g *guestSpec, v *VM) {
	cluster := host.Proxmox.ClusterID
	v.Discovered, v.GuestType, v.VMID = true, g.kind, g.vmid
	v.Subtype = "vm"
	if g.kind == "lxc" {
		v.Subtype = "lxc"
	}
	v.Ref = protocol.ProxmoxGuestRef(cluster, g.kind, g.vmid)
	v.OSType = g.ostype
	v.MACs = []string{r.mac(macProxmox)}
	disks := []struct {
		pool string
		size int
	}{{g.pool, g.diskGiB}}
	if g.dataGiB > 0 {
		disks = append(disks, struct {
			pool string
			size int
		}{g.dataPool, g.dataGiB})
	}
	for i, d := range disks {
		pool := b.poolFor(host.Name, d.pool)
		if pool == nil {
			continue
		}
		name := fmt.Sprintf("scsi%d", i)
		vol := fmt.Sprintf("vm-%d-disk-%d", g.vmid, i)
		if g.kind == "lxc" {
			name = "rootfs"
			if i > 0 {
				name = fmt.Sprintf("mp%d", i-1)
			}
			if pool.Type == "zfs" {
				vol = fmt.Sprintf("subvol-%d-disk-%d", g.vmid, i)
			}
		}
		volid := d.pool + ":" + vol
		v.Disks = append(v.Disks, Disk{Name: name, Pool: pool.Key, Volume: volid, Size: gib(float64(d.size)),
			Ref: protocol.ProxmoxDiskRef(cluster, volid)})
	}
}

// addPools adds the catalog pools whose host is part of the plan.
func (b *builder) addPools(specs []poolSpec) {
	for _, s := range specs {
		idx, ok := b.srvIndex[s.host]
		if !ok {
			continue
		}
		host := &b.p.Servers[idx]
		p := Pool{Name: s.name, Type: s.typ, Location: host.Location, Total: gib(float64(s.totalGiB)),
			Shared: s.shared, Content: s.content, Source: s.source, Notes: s.notes}
		switch {
		case s.shared:
			p.Key = "pool:shared:" + host.Proxmox.ClusterID + ":" + s.name
			p.Reporters = make([]string, 0, len(s.reporters))
			for _, n := range s.reporters {
				p.Reporters = append(p.Reporters, serverKey(n))
			}
			p.Ref = protocol.ProxmoxStorageRef(host.Proxmox.ClusterID, host.Name, s.name, true)
		default:
			p.Key, p.Host = poolKey(s.host, s.name), host.Key
			p.Reporters = []string{host.Key}
			switch s.source {
			case "proxmox":
				p.Ref = protocol.ProxmoxStorageRef(host.Proxmox.ClusterID, host.Name, s.name, false)
			case "agent":
				p.Ref = protocol.ZFSPoolRef(s.name)
			}
		}
		b.p.Pools = append(b.p.Pools, p)
	}
}

// poolFor finds the storage named storage as seen from a node: its own
// pool, else a shared storage of its cluster.
func (b *builder) poolFor(node, storage string) *Pool {
	for i := range b.p.Pools {
		p := &b.p.Pools[i]
		if p.Name != storage {
			continue
		}
		if p.Host == serverKey(node) {
			return p
		}
		for _, r := range p.Reporters {
			if p.Shared && r == serverKey(node) {
				return p
			}
		}
	}
	return nil
}

// addContainers adds the Docker containers of every Docker host.
func (b *builder) addContainers() {
	for i := range b.p.Servers {
		s := &b.p.Servers[i]
		if s.Agent.Docker {
			b.containersOf(s.Key, b.servers[s.Name].role)
		}
	}
	for i := range b.p.VMs {
		v := &b.p.VMs[i]
		if v.Agent.Docker {
			b.containersOf(v.Key, v.Role)
		}
	}
}

func (b *builder) containersOf(hostKey, roleName string) {
	r := newRNG(b.seed, "containers:"+hostKey)
	for _, c := range dockerRoleOf(roleName) {
		state := c.state
		if state == "" {
			state = "running"
		}
		b.p.Containers = append(b.p.Containers, Container{
			Key: ctKey(hostKey, c.name), Name: c.name, Host: hostKey, Image: c.image, State: state,
			ID: r.hex(64), Ports: c.ports, CPU: c.cpu, MemBytes: int64(c.memMiB) << 20,
			NetBps: int64(c.mbps * 1e6), Age: r.duration(6*time.Hour, 60*24*time.Hour),
		})
	}
}

func nonEmpty(list ...string) []string {
	var out []string
	for _, s := range list {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
