package seed

import (
	"math"
	"time"
)

// campaign is the traffic spike every web-facing host shows in the history
// (a marketing campaign nine days before the plan was applied).
var campaign = Window{Ago: 9*24*time.Hour + 5*time.Hour, Dur: 2*time.Hour + 40*time.Minute}

// campaignRoles are the workloads hit by the campaign.
var campaignRoles = map[string]bool{"web": true, "edge": true, "shop": true, "cache": true}

// computeLoads derives every host's load profile: VMs from their role,
// hypervisors from the sum of their running guests, so a node's uplink
// carries what its VMs send and receive.
func (b *builder) computeLoads() {
	attackSpikes := b.attackSpikes()
	type agg struct {
		rx, tx, cpuBase, cpuPeak, mem float64
		spike                         bool
	}
	perHost := map[string]*agg{}
	for i := range b.p.VMs {
		v := &b.p.VMs[i]
		r := newRNG(b.seed, "load:"+v.Key)
		v.Load = profileFor(b.seed, v.Key, role(v.Role), r, v.CPUs, v.MemoryBytes, vmDiskTotal(v), vmDiskUsed(v, r))
		v.Load.Spikes = append(v.Load.Spikes, attackSpikes[v.Key]...)
		if campaignRoles[v.Role] {
			v.Load.Spikes = append(v.Load.Spikes, Spike{Window: campaign, Factor: 4.2})
		}
		if !v.Running() {
			continue
		}
		a := perHost[v.Parent]
		if a == nil {
			a = &agg{}
			perHost[v.Parent] = a
		}
		a.rx += float64(v.Load.RxPeak)
		a.tx += float64(v.Load.TxPeak)
		a.cpuBase += v.Load.CPUBase * float64(v.CPUs)
		a.cpuPeak += v.Load.CPUPeak * float64(v.CPUs)
		a.mem += float64(v.MemoryBytes) * 0.82
		a.spike = a.spike || campaignRoles[v.Role]
	}
	for i := range b.p.Servers {
		s := &b.p.Servers[i]
		spec := b.servers[s.Name]
		r := newRNG(b.seed, "load:"+s.Key)
		var total, used int64
		for _, f := range s.Filesystems {
			total += f.Total
			used += int64(f.UsedFrac * float64(f.Total))
		}
		p := profileFor(b.seed, s.Key, role(spec.role), r, s.Threads, s.MemoryBytes, total, float64(used)/float64(max(total, 1)))
		if a := perHost[s.Key]; a != nil {
			threads := float64(max(s.Threads, 1))
			p.RxPeak += int64(a.rx)
			p.TxPeak += int64(a.tx)
			p.CPUBase = math.Min(p.CPUBase*0.3+a.cpuBase/threads, 70)
			p.CPUPeak = math.Min(p.CPUPeak*0.3+a.cpuPeak/threads, 88)
			memFrac := clamp(a.mem/float64(s.MemoryBytes)+0.05, 0.2, 0.92)
			p.MemBase, p.MemPeak = memFrac*0.97, math.Min(memFrac*1.04, 0.95)
			if a.spike {
				p.Spikes = append(p.Spikes, Spike{Window: campaign, Factor: 2.6})
			}
		}
		if campaignRoles[spec.role] {
			p.Spikes = append(p.Spikes, Spike{Window: campaign, Factor: 3.8})
		}
		p.Spikes = append(p.Spikes, attackSpikes[s.Key]...)
		if s.CapacityMbps > 0 {
			limit := int64(float64(s.CapacityMbps) * 1e6 * 0.55)
			p.RxPeak, p.TxPeak = min(p.RxPeak, limit), min(p.TxPeak, limit)
		}
		s.Load = p
	}
}

// profileFor builds a profile from a role with per-host variations.
func profileFor(seed uint64, key string, rs roleSpec, r rng, cores int, mem, diskTotal int64, diskUsed float64) LoadProfile {
	v := func(x float64) float64 { return x * r.between(0.85, 1.15) }
	return LoadProfile{
		Key: hash64(itoa(int(seed)) + "/" + key), CPUBase: v(rs.cpuBase), CPUPeak: v(rs.cpuPeak), Cores: cores,
		MemTotal: mem, MemBase: rs.memBase, MemPeak: rs.memPeak * r.between(0.97, 1.03),
		DiskTotal: diskTotal, DiskUsed: diskUsed, DiskGrowth: r.between(0.005, 0.03),
		RxPeak: int64(v(rs.rxMbps) * 1e6), TxPeak: int64(v(rs.txMbps) * 1e6), Trough: rs.trough,
		PeakHour: rs.peakHour + r.between(-0.6, 0.6), Weekend: rs.weekend, Bursty: rs.bursty,
	}
}

func vmDiskTotal(v *VM) int64 {
	if len(v.Filesystems) == 0 {
		return v.DiskBytes
	}
	var t int64
	for _, f := range v.Filesystems {
		t += f.Total
	}
	return t
}

func vmDiskUsed(v *VM, r rng) float64 {
	if len(v.Filesystems) == 0 {
		return r.between(0.25, 0.6)
	}
	var t, u float64
	for _, f := range v.Filesystems {
		t += float64(f.Total)
		u += f.UsedFrac * float64(f.Total)
	}
	return u / math.Max(t, 1)
}

// attackSpikes maps assets to the residual traffic of the attacks they
// received (mitigation scrubs most of it upstream), hosts included.
func (b *builder) attackSpikes() map[string][]Spike {
	out := map[string][]Spike{}
	for _, a := range b.p.Attacks {
		if a.Active {
			continue // live mode draws the attack in progress
		}
		asset := b.assetOfIP(a.IP)
		if asset == "" {
			continue
		}
		f := 1.4 + math.Min(float64(a.PeakBps)/20e9, 1.6)
		w := Spike{Window: Window{Ago: a.StartAgo, Dur: a.Dur}, Factor: f}
		out[asset] = append(out[asset], w)
		if idx, ok := b.vmIndex[nameOf(asset)]; ok && asset == vmKey(nameOf(asset)) {
			out[b.p.VMs[idx].Parent] = append(out[b.p.VMs[idx].Parent], w)
		}
	}
	return out
}

// assetOfIP returns the key of the asset holding ip (address or routed block).
func (b *builder) assetOfIP(ip string) string {
	for _, a := range b.p.Addresses {
		if a.IP == ip && a.Asset != "" {
			return a.Asset
		}
	}
	if sn := b.subnetOf(ip); sn != nil && sn.routedTo != "" {
		return serverKey(sn.routedTo)
	}
	return ""
}

// nameOf strips the type prefix of a key ("vm:web-01" → "web-01").
func nameOf(key string) string {
	for i := 0; i < len(key); i++ {
		if key[i] == ':' {
			return key[i+1:]
		}
	}
	return key
}
