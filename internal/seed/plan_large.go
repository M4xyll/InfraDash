package seed

import "fmt"

// Generated hypervisors of the large size: six more Paris cluster nodes and
// four standalone Frankfurt nodes, each running a dozen application VMs.
const (
	largeParNodes   = 6
	largeFraNodes   = 4
	largeParGuests  = 14
	largeFraGuests  = 12
	largeStoppedOne = 15 // one guest in N is stopped
)

// largeRoles cycles the workloads of generated guests: name prefix, role,
// whether it runs Docker, size.
var largeRoles = []struct {
	prefix, role          string
	docker                bool
	cpus, memGiB, diskGiB int
}{
	{"app", "web", true, 4, 8, 60},
	{"api", "generic", false, 4, 8, 40},
	{"k8s-worker", "k8s-worker", false, 8, 32, 120},
	{"batch", "ci", true, 8, 16, 150},
	{"cache", "cache", false, 2, 8, 30},
	{"worker", "queue", false, 4, 16, 80},
	{"svc", "app", false, 2, 4, 30},
}

// largeExtras returns the generated servers, guests and pools.
func largeExtras(seed uint64) ([]serverSpec, []guestSpec, []poolSpec) {
	var servers []serverSpec
	var pools []poolSpec
	for i := 0; i < largeParNodes; i++ {
		n := 4 + i
		name := fmt.Sprintf("pve-par-%02d", n)
		servers = append(servers, serverSpec{min: SizeLarge, name: name, site: "par", subtype: "dedicated", role: "hypervisor",
			hypervisor: "proxmox", cluster: "par-pve", cpu: "AMD EPYC 9354P 32-Core Processor", cores: 32, threads: 64, memGiB: 384,
			disks: []int{1920, 1920, 3840, 3840}, nicMbps: 10000, capacityMbps: 10000,
			pub4: fmt.Sprintf("203.0.113.%d", 10+n), priv4: fmt.Sprintf("10.10.0.%d", 10+n), pub6: fmt.Sprintf("2001:db8:10::%d", 10+n),
			costCents: 38900, platform: "debian", version: "12.7", kernel: pveKernel, agent: true, ipmi: true, ageDays: 90 + 20*i,
			tags: []string{"proxmox", "prod", "ceph"}, description: fmt.Sprintf("Proxmox VE node %d of the Paris cluster.", n)})
		pools = append(pools,
			poolSpec{min: SizeLarge, host: name, name: "local", typ: "dir", totalGiB: 98, usedFrac: 0.25, content: []string{"iso", "vztmpl", "backup"}, source: "proxmox"},
			poolSpec{min: SizeLarge, host: name, name: "local-lvm", typ: "lvm-thin", totalGiB: 1700, content: []string{"images", "rootdir"}, source: "proxmox"})
	}
	for i := 0; i < largeFraNodes; i++ {
		n := 2 + i
		name := fmt.Sprintf("pve-fra-%02d", n)
		servers = append(servers, serverSpec{min: SizeLarge, name: name, site: "fra", subtype: "baremetal", role: "hypervisor",
			hypervisor: "proxmox", cpu: "AMD EPYC 9254 24-Core Processor", cores: 24, threads: 48, memGiB: 384,
			disks: []int{3840, 3840, 3840, 3840}, nicMbps: 25000, capacityMbps: 10000,
			pub4: fmt.Sprintf("198.51.100.%d", 51+n), priv4: fmt.Sprintf("10.20.0.%d", 13+n), pub6: fmt.Sprintf("2001:db8:20::%d", 13+n),
			costCents: 14500, platform: "debian", version: "12.7", kernel: pveKernel, agent: true, ipmi: true, ageDays: 60 + 15*i,
			tags: []string{"proxmox", "prod"}, description: "Standalone Proxmox VE node (ZFS mirror of NVMe)."})
		pools = append(pools,
			poolSpec{min: SizeLarge, host: name, name: "local", typ: "dir", totalGiB: 98, usedFrac: 0.2, content: []string{"iso", "vztmpl", "backup"}, source: "proxmox"},
			poolSpec{min: SizeLarge, host: name, name: "local-zfs", typ: "zfs", totalGiB: 6900, content: []string{"images", "rootdir"}, source: "proxmox"})
	}
	return servers, largeGuests(seed), pools
}

// largeGuests generates the guests of the large-size nodes.
func largeGuests(seed uint64) []guestSpec {
	r := newRNG(seed, "large-guests")
	counters := map[string]int{"k8s-worker": 5}
	var out []guestSpec
	ip := 10
	vmid := 200
	add := func(host, site string, n int, pool string, subnetBase string) {
		for j := 0; j < n; j++ {
			lr := largeRoles[(j+len(out))%len(largeRoles)]
			counters[lr.prefix]++
			g := guestSpec{min: SizeLarge, host: host, name: fmt.Sprintf("%s-%02d", lr.prefix, counters[lr.prefix]),
				kind: "qemu", role: lr.role, vmid: vmid, cpus: lr.cpus, memGiB: lr.memGiB, diskGiB: lr.diskGiB, pool: pool,
				priv4: fmt.Sprintf("%s.%d.%d", subnetBase, 8+ip/240, 10+ip%240), ostype: "l26",
				agent: lr.docker, docker: lr.docker, tags: []string{lr.prefix, site, "generated"}, ageDays: r.intn(5, 300)}
			if r.IntN(largeStoppedOne) == 0 {
				g.stopped, g.agent, g.docker = true, false, false
			}
			out = append(out, g)
			ip++
			vmid++
		}
	}
	for i := 0; i < largeParNodes; i++ {
		pool := "ceph-vm"
		if i%2 == 1 {
			pool = "local-lvm"
		}
		add(fmt.Sprintf("pve-par-%02d", 4+i), "par", largeParGuests, pool, "10.10")
	}
	ip = 10
	for i := 0; i < largeFraNodes; i++ {
		vmid = 100 // standalone nodes: own VMID space
		add(fmt.Sprintf("pve-fra-%02d", 2+i), "fra", largeFraGuests, "local-zfs", "10.20")
	}
	return out
}
