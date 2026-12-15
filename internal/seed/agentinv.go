package seed

import (
	"strings"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
)

// AgentVersion is the version the fake agents announce.
const AgentVersion = "1.4.2"

// agentHost is a server or VM that runs a fake agent.
type agentHost struct {
	Host   *Host
	Server *Server // nil for VMs
	VM     *VM     // nil for servers
}

// AgentHosts lists the hosts with an agent, servers first (their inventory
// creates the VMs whose own agents enroll afterwards).
func (p *Plan) AgentHosts() []agentHost {
	var out []agentHost
	for i := range p.Servers {
		if p.Servers[i].Agent.Enabled {
			out = append(out, agentHost{Host: &p.Servers[i].Host, Server: &p.Servers[i]})
		}
	}
	for i := range p.VMs {
		if p.VMs[i].Agent.Enabled {
			out = append(out, agentHost{Host: &p.VMs[i].Host, VM: &p.VMs[i]})
		}
	}
	return out
}

// hostInfo is the HostInfo the agent of h reports.
func (h agentHost) hostInfo(anchor time.Time) protocol.HostInfo {
	info := protocol.HostInfo{
		Hostname: h.Host.Hostname, OS: "linux", Platform: h.Host.Platform, PlatformVersion: h.Host.PlatformVersion,
		KernelVersion: h.Host.Kernel, Arch: h.Host.Arch, MachineID: h.Host.MachineID,
		SwapTotal: uint64(gib(8)), BootTime: anchor.Add(-h.Host.BootAgo).UTC().Truncate(time.Second),
		PrimaryIP: primaryIP(h.Host.NICs),
	}
	if s := h.Server; s != nil {
		info.CPUModel, info.CPUCores, info.CPUThreads, info.MemoryTotal = s.CPUModel, s.Cores, s.Threads, uint64(s.MemoryBytes)
		if s.Proxmox != nil {
			info.Virtualization, info.VirtualizationRole = "kvm", "host"
		}
	} else {
		v := h.VM
		info.CPUModel, info.CPUCores, info.CPUThreads, info.MemoryTotal = "QEMU Virtual CPU version 2.5+", v.CPUs, v.CPUs, uint64(v.MemoryBytes)
		info.Virtualization, info.VirtualizationRole = "kvm", "guest"
		if v.Subtype == "lxc" {
			info.Virtualization = "lxc"
		}
	}
	return info
}

func primaryIP(nics []NIC) string {
	for _, n := range nics {
		if !n.Uplink {
			continue
		}
		for _, a := range n.Addresses {
			if ip := strings.SplitN(a, "/", 2)[0]; !strings.Contains(ip, ":") {
				return ip
			}
		}
	}
	return ""
}

// capabilities advertised by the agent of h.
func (h agentHost) capabilities() []string {
	caps := []string{}
	if h.Host.Agent.Docker {
		caps = append(caps, protocol.CapDocker)
	}
	if h.Server != nil && h.Server.Proxmox != nil {
		caps = append(caps, protocol.CapProxmox)
	}
	if h.Host.Agent.ZFS {
		caps = append(caps, protocol.CapZFS)
	}
	return caps
}

// EnrollRequest builds the enrollment request of h (token filled later).
func (p *Plan) EnrollRequest(h agentHost, token string, anchor time.Time) *protocol.EnrollRequest {
	req := &protocol.EnrollRequest{
		Token: token, Name: h.Host.Name, AgentVersion: AgentVersion, ProtocolVersion: protocol.Version,
		Host: h.hostInfo(anchor), Capabilities: h.capabilities(),
		MACAddresses: []string{}, IPAddresses: []string{},
	}
	for _, n := range h.Host.NICs {
		if !n.Virtual {
			req.MACAddresses = append(req.MACAddresses, n.MAC)
		}
		for _, a := range n.Addresses {
			req.IPAddresses = append(req.IPAddresses, strings.SplitN(a, "/", 2)[0])
		}
	}
	return req
}

// Inventory builds the full inventory h's agent reports at anchor.
func (p *Plan) Inventory(h agentHost, anchor time.Time) *protocol.Inventory {
	inv := &protocol.Inventory{
		Host: h.hostInfo(anchor), Interfaces: []protocol.NetInterface{}, Filesystems: []protocol.Filesystem{},
		Guests: []protocol.Guest{}, Containers: []protocol.Container{}, StoragePools: []protocol.StoragePool{},
	}
	for _, n := range h.Host.NICs {
		inv.Interfaces = append(inv.Interfaces, protocol.NetInterface{Name: n.Name, MAC: n.MAC, Addresses: n.Addresses,
			MTU: mtuOf(n), SpeedMbps: n.SpeedMbps, IsUp: true, IsUplink: n.Uplink, IsVirtual: n.Virtual})
	}
	for _, f := range h.Host.Filesystems {
		inv.Filesystems = append(inv.Filesystems, protocol.Filesystem{Mountpoint: f.Mountpoint, Device: f.Device,
			FSType: f.FSType, Total: uint64(f.Total), Used: uint64(f.UsedFrac * float64(f.Total))})
	}
	if s := h.Server; s != nil && s.Proxmox != nil {
		inv.Hypervisor = "proxmox"
		inv.Proxmox = &protocol.ProxmoxInfo{Version: s.Proxmox.Version, ClusterID: s.Proxmox.ClusterID, Node: s.Proxmox.Node}
		inv.Guests = p.guestsOf(s.Key)
		inv.GuestsComplete = true
	}
	if h.Host.Agent.Docker {
		inv.Containers = p.containersOf(h.Host.Key, anchor)
		inv.ContainersComplete = true
	}
	for _, pl := range p.Pools {
		if pl.Source == SourceManual || !contains(pl.Reporters, h.Host.Key) {
			continue
		}
		inv.StoragePools = append(inv.StoragePools, protocol.StoragePool{ExternalRef: pl.Ref, Name: pl.Name, Type: pl.Type,
			Total: uint64(pl.Total), Used: uint64(pl.Used), Shared: pl.Shared, Enabled: true, Content: nonNilStrings(pl.Content)})
	}
	inv.StorageComplete = len(inv.StoragePools) > 0
	return inv
}

func mtuOf(n NIC) int {
	if strings.HasPrefix(n.Name, "ens1f") {
		return 9000 // Ceph network uses jumbo frames
	}
	return 1500
}

// guestsOf lists the Proxmox guests of a node as its agent reports them.
func (p *Plan) guestsOf(serverKey string) []protocol.Guest {
	out := []protocol.Guest{}
	for i := range p.VMs {
		v := &p.VMs[i]
		if v.Parent != serverKey || !v.Discovered {
			continue
		}
		g := protocol.Guest{ExternalRef: v.Ref, Type: v.GuestType, VMID: v.VMID, Name: v.Name, State: v.State,
			CPUs: v.CPUs, MemoryMax: uint64(v.MemoryBytes), DiskMax: uint64(v.DiskBytes), OSType: v.OSType,
			MACAddresses: v.MACs, IPAddresses: []string{}, Tags: v.Tags, Disks: []protocol.GuestDisk{}}
		if v.Running() {
			g.IPAddresses = append(g.IPAddresses, v.IPs...)
		}
		for _, d := range v.Disks {
			g.Disks = append(g.Disks, protocol.GuestDisk{ExternalRef: d.Ref, StorageRef: p.poolRef(d.Pool),
				Name: d.Name, Volume: d.Volume, SizeBytes: uint64(d.Size)})
		}
		out = append(out, g)
	}
	return out
}

func (p *Plan) poolRef(key string) string {
	for _, pl := range p.Pools {
		if pl.Key == key {
			return pl.Ref
		}
	}
	return ""
}

// containersOf lists the Docker containers of a host.
func (p *Plan) containersOf(hostKey string, anchor time.Time) []protocol.Container {
	out := []protocol.Container{}
	for _, c := range p.Containers {
		if c.Host != hostKey {
			continue
		}
		created := anchor.Add(-c.Age).UTC().Truncate(time.Second)
		status := "Up " + humanAge(c.Age)
		if c.State != "running" {
			status = "Exited (1) " + humanAge(c.Age/3) + " ago"
			if c.State == "restarting" {
				status = "Restarting (1) 12 seconds ago"
			}
		}
		out = append(out, protocol.Container{ExternalRef: protocol.DockerContainerRef(c.ID), ID: c.ID, Name: c.Name,
			Image: c.Image, State: c.State, Status: status, Runtime: "runc", CreatedAt: created, Ports: nonNilStrings(c.Ports)})
	}
	return out
}

func humanAge(d time.Duration) string {
	switch {
	case d >= 48*time.Hour:
		return itoa(int(d.Hours()/24)) + " days"
	case d >= 2*time.Hour:
		return itoa(int(d.Hours())) + " hours"
	default:
		return itoa(max(int(d.Minutes()), 1)) + " minutes"
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func nonNilStrings(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}
