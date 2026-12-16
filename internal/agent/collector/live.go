package collector

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/M4xyll/InfraDash/pkg/protocol"
)

// LiveSample is what a report carries every tick.
type LiveSample struct {
	At           time.Time
	Metrics      protocol.HostMetrics
	Guests       []protocol.GuestReport // Proxmox guests then containers
	Disks        []protocol.SmartDisk   // SMART health snapshot (cached, refreshed every few minutes)
	Capabilities []string
	Statuses     []Status
}

// Live collects host metrics and guest live metrics. Host metrics are read
// while the Docker and Proxmox calls (bounded to a few seconds) run
// concurrently. It never fails: problems are reported in Statuses.
func (c *Collector) Live(ctx context.Context, t Toggles) *LiveSample {
	s := &LiveSample{At: c.now().UTC(), Guests: []protocol.GuestReport{}}
	st := &statusSet{}
	var dockerReports, pveReports []protocol.GuestReport
	var disks []protocol.SmartDisk
	var wg sync.WaitGroup
	wg.Go(func() { dockerReports = c.liveDocker(ctx, t, st) })
	wg.Go(func() { pveReports = c.liveProxmox(ctx, t, st) })
	if c.smart != nil {
		wg.Go(func() { disks = c.smart.snapshot(ctx, st) })
	}
	c.liveHost(ctx, &s.Metrics, st)
	wg.Wait()

	s.Guests = append(s.Guests, pveReports...)
	s.Guests = append(s.Guests, dockerReports...)
	if limit := protocol.MaxGuests + protocol.MaxContainers; len(s.Guests) > limit {
		s.Guests = s.Guests[:limit]
	}
	s.Disks = disks
	s.Statuses = st.sorted()
	s.Capabilities = capabilities(s.Statuses)
	if c.zfs != nil {
		s.Capabilities = append(s.Capabilities, protocol.CapZFS)
	}
	if c.pbsDetected {
		s.Capabilities = append(s.Capabilities, protocol.CapPBS)
	}
	if c.smart != nil {
		s.Capabilities = append(s.Capabilities, protocol.CapSmart)
	}
	slices.Sort(s.Capabilities)
	return s
}

// liveHost fills the host metrics, each part isolated from the others.
func (c *Collector) liveHost(ctx context.Context, m *protocol.HostMetrics, st *statusSet) {
	m.Interfaces = []protocol.InterfaceMetrics{}
	c.run(st, NameCPU, func() (string, error) {
		pct, err := c.cpu.percent(ctx)
		m.CPUPercent = pct
		return "", err
	})
	c.run(st, NameMemory, func() (string, error) { return "", readMemory(ctx, m) })
	c.run(st, NameLoad, func() (string, error) { return "", readLoad(ctx, m) })
	c.run(st, NameFilesystems, func() (string, error) {
		fss, err := c.fs.list(ctx, false)
		m.DiskUsed, m.DiskTotal = DiskTotals(fss)
		return fmt.Sprintf("%d local filesystems", len(fss)), err
	})
	c.run(st, NameNetwork, func() (string, error) {
		ns, err := c.net.sample(ctx)
		m.NetRxBps, m.NetTxBps = ns.rxBps, ns.txBps
		if ns.interfaces != nil {
			m.Interfaces = ns.interfaces
		}
		return fmt.Sprintf("%d interfaces", len(m.Interfaces)), err
	})
}

// liveDocker returns container live metrics when Docker is usable.
func (c *Collector) liveDocker(ctx context.Context, t Toggles, st *statusSet) []protocol.GuestReport {
	if !c.dockerUsable(t, st) {
		return nil
	}
	var out []protocol.GuestReport
	c.run(st, NameDocker, func() (string, error) {
		r, err := c.docker.live(ctx)
		out = r
		return fmt.Sprintf("%d containers", len(r)), err
	})
	return out
}

// dockerUsable records why Docker is skipped, if it is.
func (c *Collector) dockerUsable(t Toggles, st *statusSet) bool {
	switch {
	case c.docker == nil:
		st.add(NameDocker, StateDisabled, c.dockerReason)
	case !t.Docker:
		st.add(NameDocker, StateDisabled, "disabled by the server (agent settings)")
	case !c.docker.available():
		st.add(NameDocker, StateUnavailable, "socket "+c.docker.client.socket+" not found")
	default:
		return true
	}
	return false
}

// liveProxmox returns guest live metrics when the Proxmox collector runs.
func (c *Collector) liveProxmox(ctx context.Context, t Toggles, st *statusSet) []protocol.GuestReport {
	if !c.proxmoxUsable(t, st) {
		return nil
	}
	var out []protocol.GuestReport
	c.run(st, NameProxmox, func() (string, error) {
		r, err := c.proxmox.live(ctx)
		out = r
		return fmt.Sprintf("%d guests", len(r)), err
	})
	return out
}

// proxmoxUsable records why Proxmox is skipped, if it is.
func (c *Collector) proxmoxUsable(t Toggles, st *statusSet) bool {
	switch {
	case c.proxmox == nil:
		st.add(NameProxmox, c.proxmoxReasonKind, c.proxmoxReason)
	case !t.Proxmox:
		st.add(NameProxmox, StateDisabled, "disabled by the server (agent settings)")
	default:
		return true
	}
	return false
}
