package seed

import (
	"math"
	"net/netip"
	"strings"
	"time"
)

// computePoolUsage sets pool usage from the disks they hold: thin pools
// (lvm-thin, zfs, ceph) are filled to a fraction of what is allocated, thick
// LVM to exactly what is allocated; manual pools get manual allocations for
// the customer VMs they host.
func (b *builder) computePoolUsage(specs []poolSpec) {
	byKey := map[string]*poolSpec{}
	for i := range specs {
		s := &specs[i]
		if s.shared {
			for j := range b.p.Pools {
				if b.p.Pools[j].Shared && b.p.Pools[j].Name == s.name && b.p.Pools[j].Host == "" {
					byKey[b.p.Pools[j].Key] = s
				}
			}
			continue
		}
		byKey[poolKey(s.host, s.name)] = s
	}
	allocated := map[string]float64{}
	for i := range b.p.VMs {
		v := &b.p.VMs[i]
		r := newRNG(b.seed, "fill:"+v.Key)
		for _, d := range v.Disks {
			allocated[d.Pool] += float64(d.Size) * r.between(0.35, 0.72)
		}
		if !v.Discovered {
			if pool := b.poolFor(nameOf(v.Parent), b.guestPool(v.Name)); pool != nil {
				b.p.Allocs = append(b.p.Allocs, Allocation{Pool: pool.Key, Asset: v.Key, Name: v.Name + "-disk0",
					Size: v.DiskBytes, Notes: "Customer: " + v.Customer})
				fill := 1.0
				if pool.Type == "lvm-thin" {
					fill = r.between(0.4, 0.7)
				}
				allocated[pool.Key] += float64(v.DiskBytes) * fill
			}
		}
	}
	for i := range b.p.Pools {
		p := &b.p.Pools[i]
		spec := byKey[p.Key]
		used := allocated[p.Key] + 0.015*float64(p.Total)
		if spec != nil && spec.usedFrac > 0 {
			used = math.Max(used, spec.usedFrac*float64(p.Total))
		}
		p.Used = int64(math.Min(used, 0.97*float64(p.Total)))
	}
}

// guestPool returns the main storage of a catalog VM.
func (b *builder) guestPool(name string) string {
	for _, g := range guestCatalog {
		if g.name == name {
			return g.pool
		}
	}
	for _, g := range largeGuests(b.seed) {
		if g.name == name {
			return g.pool
		}
	}
	return ""
}

// assetKeyByName resolves a catalog asset name to its plan key.
func (b *builder) assetKeyByName(name string) string {
	if _, ok := b.vmIndex[name]; ok {
		return vmKey(name)
	}
	if _, ok := b.srvIndex[name]; ok {
		return serverKey(name)
	}
	return ""
}

func (b *builder) addBackups() {
	targets := map[string]bool{}
	for _, t := range targetCatalog {
		if !b.p.Size.includes(t.min) {
			continue
		}
		bt := BackupTarget{Key: "bt:" + t.key, Name: t.name, Type: t.typ, Location: t.site, Provider: t.provider,
			Endpoint: t.endpoint, CapacitySource: t.capacitySource, Mountpoint: t.mount,
			Total: gib(float64(t.totalGiB)), Used: gib(float64(t.usedGiB)), Warn: t.warn, Notes: t.notes}
		if t.asset != "" {
			bt.Asset = b.assetKeyByName(t.asset)
			if bt.Asset == "" && t.capacitySource == "agent" {
				continue
			}
		}
		targets[t.key] = true
		b.p.Targets = append(b.p.Targets, bt)
	}
	for i, j := range jobCatalog {
		asset := b.assetKeyByName(j.asset)
		if !b.p.Size.includes(j.min) || !targets[j.target] || asset == "" {
			continue
		}
		b.p.Jobs = append(b.p.Jobs, BackupJob{Key: "job:" + itoa(i), Target: "bt:" + j.target, Asset: asset,
			Name: j.name, Schedule: j.schedule, Retention: j.retention, Enabled: !j.disabled,
			LastStatus: j.status, LastSize: gib(j.sizeGiB), LastMessage: j.message, LastRunAgo: j.ago})
	}
}

// publicIPv4 returns the asset's public IPv4 (else its first IPv4).
func (b *builder) publicIPv4(key string) string {
	first := ""
	for _, a := range b.p.Addresses {
		if a.Asset != key || a.Status != "assigned" || strings.Contains(a.IP, ":") {
			continue
		}
		if ip := netip.MustParseAddr(a.IP); !ip.IsPrivate() {
			return a.IP
		}
		if first == "" {
			first = a.IP
		}
	}
	return first
}

// loopbackMirror maps a.b.c.d to 127.b.c.d: monitors point at an address
// of the demo host that ends like the asset's real one (127/8 is loopback
// on Linux), and live mode serves it.
func loopbackMirror(ip string) string {
	parts := strings.Split(ip, ".")
	if len(parts) != 4 {
		return "127.0.0.1"
	}
	return "127." + parts[1] + "." + parts[2] + "." + parts[3]
}

func (b *builder) addMonitors() {
	incident := Window{Ago: 4*24*time.Hour + 7*time.Hour, Dur: 6 * time.Minute}
	for _, m := range monitorCatalog {
		key := b.assetKeyByName(m.asset)
		ip := b.publicIPv4(key)
		if !b.p.Size.includes(m.min) || key == "" || ip == "" {
			continue
		}
		r := newRNG(b.seed, "monitor:"+m.name)
		host := loopbackMirror(ip)
		if m.unreachable {
			host = ip
		}
		mon := Monitor{Key: "mon:" + m.name, Name: m.name, Asset: key, Type: m.typ, Interval: m.interval,
			Threshold: 3, BaseLatency: m.latency, DownFor: m.downFor, FailError: m.failError, Flap: m.flap}
		switch m.typ {
		case "icmp":
			mon.Target, mon.Timeout = host, 2000
		case "tcp":
			mon.Target, mon.Port, mon.Timeout, mon.Sim = host, m.port, 3000, SimTCP
			mon.SimAddr = host + ":" + itoa(m.port)
		case "http":
			mon.Target = m.scheme + "://" + host + ":" + itoa(m.port) + m.path
			mon.Timeout, mon.Method, mon.Expected, mon.Keyword = 5000, "GET", "200-299", m.kw
			mon.VerifyTLS, mon.Sim, mon.SimAddr, mon.SimPath = false, m.scheme, host+":"+itoa(m.port), m.path
		}
		if m.downFor > 0 || m.unreachable {
			mon.Sim = SimNone // nothing answers: the check fails like the real service
		}
		for n := r.intn(0, 2); n > 0; n-- {
			mon.Outages = append(mon.Outages, Window{Ago: r.duration(12*time.Hour, 160*time.Hour), Dur: r.duration(3*time.Minute, 35*time.Minute)})
		}
		if b.siteOf(nameOf(b.hostOf(key))) == "par" {
			mon.Outages = append(mon.Outages, incident)
		}
		b.p.Monitors = append(b.p.Monitors, mon)
	}
}

// hostOf returns the server key an asset runs on (itself for servers).
func (b *builder) hostOf(key string) string {
	if idx, ok := b.vmIndex[nameOf(key)]; ok && key == vmKey(nameOf(key)) {
		return b.p.VMs[idx].Parent
	}
	return key
}

func (b *builder) addAttacks() {
	r := newRNG(b.seed, "attacks")
	var targets []string
	for _, t := range attackTargets {
		if ip := b.publicIPv4(b.assetKeyByName(t.asset)); ip != "" {
			for n := 0; n < t.weight; n++ {
				targets = append(targets, ip)
			}
		}
	}
	if len(targets) == 0 {
		return
	}
	n := map[Size]int{SizeSmall: 8, SizeMedium: 20, SizeLarge: 40}[b.p.Size]
	for i := 0; i < n; i++ {
		bps := r.logUniform(0.6e9, 180e9)
		pkt := r.between(70, 900)
		b.p.Attacks = append(b.p.Attacks, Attack{
			ID: "evt-" + r.hex(12), IP: pick(r, targets), Vector: pick(r, attackVectors),
			PeakBps: int64(bps), PeakPps: int64(bps / 8 / pkt),
			StartAgo: r.duration(3*time.Hour, 30*24*time.Hour-2*time.Hour), Dur: time.Duration(r.logUniform(180, 4*3600)) * time.Second,
		})
	}
	if ip := b.publicIPv4(b.assetKeyByName(activeAttack.asset)); ip != "" {
		a := activeAttack
		b.p.Attacks = append(b.p.Attacks, Attack{ID: "evt-" + r.hex(12), IP: ip, Vector: a.vector,
			PeakBps: int64(a.gbps * 1e9), PeakPps: int64(a.mpps * 1e6), StartAgo: a.ago, Active: true})
	}
}
