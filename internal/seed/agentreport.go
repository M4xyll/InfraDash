package seed

import (
	"math"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
)

// Boost lets live mode add incidents on top of the profiles: a factor on the
// inbound traffic of an asset (an attack being scrubbed) keyed by plan key.
type Boost map[string]float64

// Report builds the periodic report h's agent sends at t. Values come from
// the load profiles (anchor = time the history was drawn against), so the
// live curve continues the backfilled one.
func (p *Plan) Report(h agentHost, t, anchor time.Time, boost Boost) *protocol.Report {
	m, pt := p.hostMetrics(h, t, anchor, boost)
	rep := &protocol.Report{
		ProtocolVersion: protocol.Version, AgentVersion: AgentVersion, Timestamp: t.UTC(),
		Capabilities: h.capabilities(), Metrics: m,
	}
	rep.Metrics.Interfaces = interfaceRates(h.Host.NICs, pt)
	if h.Server != nil && h.Server.Proxmox != nil {
		rep.Guests = append(rep.Guests, p.guestReports(h.Host.Key, t, anchor, boost)...)
	}
	if h.Host.Agent.Docker {
		rep.Guests = append(rep.Guests, p.containerReports(h.Host.Key, t, anchor)...)
	}
	return rep
}

// hostMetrics are the host-level metrics of h's report at t (shared with
// the history backfill so both draw the same values).
func (p *Plan) hostMetrics(h agentHost, t, anchor time.Time, boost Boost) (protocol.HostMetrics, Point) {
	pt := h.Host.Load.At(t, anchor)
	rxBoost := boostFor(boost, h.Host.Key)
	if h.Server != nil && len(boost) > 0 {
		for i := range p.VMs {
			if p.VMs[i].Parent == h.Host.Key {
				rxBoost = math.Max(rxBoost, boostFor(boost, p.VMs[i].Key))
			}
		}
	}
	pt.Rx = int64(float64(pt.Rx) * rxBoost)
	jitter := noise(h.Host.Load.Key^0x1234, t.Unix()/10)
	return protocol.HostMetrics{
		CPUPercent: pt.CPU, Load1: pt.Load1, Load5: round2(pt.Load1 * (0.92 + 0.05*jitter)), Load15: round2(pt.Load1 * 0.88),
		MemoryUsed: uint64(pt.MemUsed), MemoryTotal: uint64(h.Host.Load.MemTotal),
		SwapUsed: uint64(gib(0.05 + 0.2*math.Abs(jitter))), SwapTotal: uint64(gib(8)),
		DiskUsed: uint64(pt.DiskUsed), DiskTotal: uint64(h.Host.Load.DiskTotal),
		NetRxBps: uint64(pt.Rx), NetTxBps: uint64(pt.Tx),
		UptimeSeconds: uptime(t, anchor, h.Host.BootAgo),
		Processes:     140 + int(float64(h.Host.Load.Cores)*4+30*jitter),
	}, pt
}

func boostFor(b Boost, key string) float64 {
	if f, ok := b[key]; ok && f > 1 {
		return f
	}
	return 1
}

// interfaceRates spreads the host traffic over its interfaces: the uplink
// (and the physical port behind a bridge) carries it all, the private LAN
// a share, the Ceph network the replication traffic.
func interfaceRates(nics []NIC, pt Point) []protocol.InterfaceMetrics {
	out := make([]protocol.InterfaceMetrics, 0, len(nics))
	uplinkMAC := ""
	for _, n := range nics {
		if n.Uplink {
			uplinkMAC = n.MAC
		}
	}
	for _, n := range nics {
		var rx, tx float64
		switch {
		case n.Uplink || (n.MAC == uplinkMAC && !n.Virtual):
			rx, tx = float64(pt.Rx), float64(pt.Tx)
		case n.Name == "ens1f0":
			rx, tx = float64(pt.Tx)*0.9, float64(pt.Tx)*0.85
		case n.Name == "docker0":
			rx, tx = float64(pt.Tx)*0.6, float64(pt.Rx)*0.6
		default:
			rx, tx = float64(pt.Rx)*0.3, float64(pt.Tx)*0.25
		}
		out = append(out, protocol.InterfaceMetrics{Name: n.Name, RxBps: uint64(rx), TxBps: uint64(tx), IsUplink: n.Uplink})
	}
	return out
}

// guestReports are the live metrics of a node's Proxmox guests.
func (p *Plan) guestReports(serverKey string, t, anchor time.Time, boost Boost) []protocol.GuestReport {
	var out []protocol.GuestReport
	for i := range p.VMs {
		v := &p.VMs[i]
		if v.Parent != serverKey || !v.Discovered {
			continue
		}
		out = append(out, guestMetrics(v, t, anchor, boost))
	}
	return out
}

// containerReports are the live metrics of a host's Docker containers,
// following the host's daily curve.
func (p *Plan) containerReports(hostKey string, t, anchor time.Time) []protocol.GuestReport {
	var out []protocol.GuestReport
	for _, c := range p.Containers {
		if c.Host != hostKey {
			continue
		}
		out = append(out, containerMetrics(c, t, anchor))
	}
	return out
}

// guestMetrics is what a Proxmox node reports for one of its guests.
func guestMetrics(v *VM, t, anchor time.Time, boost Boost) protocol.GuestReport {
	g := protocol.GuestReport{ExternalRef: v.Ref, State: v.State}
	if v.Running() {
		pt := v.Load.At(t, anchor)
		g.CPUPercent, g.MemoryUsed, g.MemoryTotal = pt.CPU, uint64(pt.MemUsed), uint64(v.MemoryBytes)
		g.NetRxBps, g.NetTxBps = uint64(float64(pt.Rx)*boostFor(boost, v.Key)), uint64(pt.Tx)
		g.DiskReadBps, g.DiskWriteBps = uint64(float64(pt.Tx)*0.4), uint64(float64(pt.Rx)*0.6)
		g.UptimeSeconds = uptime(t, anchor, v.BootAgo)
	}
	return g
}

// containerMetrics is what a Docker host reports for a container; running
// containers follow an evening-peaking daily curve.
func containerMetrics(c Container, t, anchor time.Time) protocol.GuestReport {
	g := protocol.GuestReport{ExternalRef: protocol.DockerContainerRef(c.ID), State: c.State}
	if c.State == "running" {
		key := hash64(c.ID)
		day := 0.35 + 0.65*shape(t, 19)
		n := 1 + 0.15*noise(key, t.Unix()/10)
		g.CPUPercent = round2(c.CPU * day * n)
		g.MemoryUsed = uint64(float64(c.MemBytes) * (0.92 + 0.06*smoothNoise(key, t, time.Hour)))
		g.NetRxBps = uint64(float64(c.NetBps) * 0.3 * day * n)
		g.NetTxBps = uint64(float64(c.NetBps) * day * n)
		g.UptimeSeconds = uptime(t, anchor, c.Age)
	}
	return g
}

// uptime is the uptime at t of something started age before anchor.
func uptime(t, anchor time.Time, age time.Duration) uint64 {
	return uint64(max(t.Sub(anchor.Add(-age)), 0).Seconds())
}
