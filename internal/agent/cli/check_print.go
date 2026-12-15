package cli

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"time"

	"github.com/infradash/infradash/internal/agent/collector"
	"github.com/infradash/infradash/pkg/protocol"
)

// maxAddressesShown bounds the addresses printed per interface.
const maxAddressesShown = 4

// printCollected prints the outcome of one live sample and one inventory.
func printCollected(p printer, live *collector.LiveSample, inv *collector.InventorySample) {
	printHost(p, inv.Inventory.Host, live.Metrics)
	printMetrics(p, live.Metrics)
	printInterfaces(p, inv.Inventory.Interfaces, live.Metrics.Interfaces)
	printFilesystems(p, inv.Inventory.Filesystems)
	printCollectors(p, mergeStatuses(inv.Statuses, live.Statuses))
	printInventorySummary(p, inv.Inventory, live)
}

func printHost(p printer, h protocol.HostInfo, m protocol.HostMetrics) {
	p.heading("Host")
	p.field("hostname", orDash(h.Hostname))
	p.field("system", joinNonEmpty(" ", h.Platform, h.PlatformVersion, parenthesize("kernel "+h.KernelVersion, h.KernelVersion != ""), h.Arch))
	if h.Virtualization != "" {
		p.field("virtualized", joinNonEmpty(" ", h.Virtualization, h.VirtualizationRole))
	}
	p.field("cpu model", fmt.Sprintf("%s (%d cores, %d threads)", orDash(h.CPUModel), h.CPUCores, h.CPUThreads))
	p.field("primary ip", orDash(h.PrimaryIP))
	p.field("uptime", humanDuration(time.Duration(m.UptimeSeconds)*time.Second))
}

func printMetrics(p printer, m protocol.HostMetrics) {
	p.heading("Live metrics")
	p.field("cpu", fmt.Sprintf("%.1f%%", m.CPUPercent))
	p.field("memory", usageText(m.MemoryUsed, m.MemoryTotal))
	if m.SwapTotal > 0 {
		p.field("swap", usageText(m.SwapUsed, m.SwapTotal))
	}
	p.field("load", fmt.Sprintf("%.2f %.2f %.2f", m.Load1, m.Load5, m.Load15))
	p.field("processes", fmt.Sprintf("%d", m.Processes))
	p.field("local disks", usageText(m.DiskUsed, m.DiskTotal))
	p.field("uplink", fmt.Sprintf("in %s, out %s", humanBps(m.NetRxBps), humanBps(m.NetTxBps)))
}

// printInterfaces lists physical, uplink and routable-addressed interfaces;
// the many guest-side ports of a hypervisor (tap, veth…) are only counted.
func printInterfaces(p printer, ifs []protocol.NetInterface, rates []protocol.InterfaceMetrics) {
	p.heading("Network interfaces")
	byName := make(map[string]protocol.InterfaceMetrics, len(rates))
	for _, r := range rates {
		byName[r.Name] = r
	}
	hidden := 0
	for _, ni := range ifs {
		if ni.IsVirtual && !ni.IsUplink && !hasRoutableAddress(ni.Addresses) {
			hidden++
			continue
		}
		line := interfaceFlags(ni)
		if r, ok := byName[ni.Name]; ok {
			line += fmt.Sprintf("  in %s, out %s", humanBps(r.RxBps), humanBps(r.TxBps))
		}
		p.field(ni.Name, line)
		if addrs := limitList(ni.Addresses, maxAddressesShown); addrs != "" {
			p.field("", addrs)
		}
	}
	if hidden > 0 {
		p.skip("%d other virtual interface(s) without routable addresses (bridge ports, veth, tap…)", hidden)
	}
	if len(ifs) == 0 {
		p.warn("no interfaces found")
	}
}

// hasRoutableAddress reports whether a CIDR list holds an address other
// than loopback or link-local.
func hasRoutableAddress(cidrs []string) bool {
	for _, c := range cidrs {
		pfx, err := netip.ParsePrefix(c)
		if err != nil {
			continue
		}
		if a := pfx.Addr(); !a.IsLinkLocalUnicast() && !a.IsLoopback() {
			return true
		}
	}
	return false
}

func interfaceFlags(ni protocol.NetInterface) string {
	flags := []string{"down"}
	if ni.IsUp {
		flags[0] = "up"
	}
	if ni.IsUplink {
		flags = append(flags, "uplink")
	}
	if ni.IsVirtual {
		flags = append(flags, "virtual")
	}
	if ni.SpeedMbps > 0 {
		flags = append(flags, fmt.Sprintf("%d Mb/s", ni.SpeedMbps))
	}
	return "[" + strings.Join(flags, ", ") + "]"
}

func printFilesystems(p printer, fss []protocol.Filesystem) {
	p.heading("Filesystems")
	for _, f := range fss {
		p.field(f.Mountpoint, fmt.Sprintf("%s  %s  (%s)", usageText(f.Used, f.Total), f.FSType, f.Device))
	}
	if len(fss) == 0 {
		p.warn("no filesystems found")
	}
}

func printCollectors(p printer, statuses []collector.Status) {
	p.heading("Collectors")
	for _, s := range statuses {
		msg := s.Name
		if s.Detail != "" {
			msg += ": " + s.Detail
		}
		switch s.State {
		case collector.StateOK:
			p.ok("%s", msg)
		case collector.StateFailed:
			p.fail("%s", msg)
		default:
			p.skip("%s (%s)", msg, s.State)
		}
	}
}

func printInventorySummary(p printer, inv *protocol.Inventory, live *collector.LiveSample) {
	p.heading("Inventory")
	if inv.Proxmox != nil {
		p.field("proxmox", fmt.Sprintf("pve-manager %s, node %s, cluster %s", orDash(inv.Proxmox.Version), inv.Proxmox.Node, inv.Proxmox.ClusterID))
	}
	running := 0
	for _, c := range inv.Containers {
		if c.State == "running" {
			running++
		}
	}
	p.field("guests", fmt.Sprintf("%d VM/LXC%s", len(inv.Guests), incomplete(inv.GuestsComplete)))
	p.field("containers", fmt.Sprintf("%d (%d running)%s", len(inv.Containers), running, incomplete(inv.ContainersComplete)))
	p.field("storage", fmt.Sprintf("%d pool(s)%s", len(inv.StoragePools), incomplete(inv.StorageComplete)))
	p.field("capabilities", orDash(strings.Join(live.Capabilities, ", ")))
}

// mergeStatuses combines the statuses of several collections, keeping for
// each collector its worst outcome (the first one on ties), sorted by name.
func mergeStatuses(lists ...[]collector.Status) []collector.Status {
	byName := map[string]collector.Status{}
	for _, list := range lists {
		for _, s := range list {
			if prev, ok := byName[s.Name]; !ok || severity(s.State) > severity(prev.State) {
				byName[s.Name] = s
			}
		}
	}
	out := make([]collector.Status, 0, len(byName))
	for _, s := range byName {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// countFailures returns how many collectors failed in any collection.
func countFailures(lists ...[]collector.Status) int {
	n := 0
	for _, s := range mergeStatuses(lists...) {
		if s.State == collector.StateFailed {
			n++
		}
	}
	return n
}

func severity(s collector.State) int {
	switch s {
	case collector.StateFailed:
		return 3
	case collector.StateUnavailable:
		return 2
	case collector.StateDisabled:
		return 1
	default:
		return 0
	}
}

func usageText(used, total uint64) string {
	if total == 0 {
		return "-"
	}
	return fmt.Sprintf("%s / %s (%s)", humanBytes(used), humanBytes(total), percent(used, total))
}

func incomplete(complete bool) string {
	if complete {
		return ""
	}
	return " (incomplete or not collected)"
}

func limitList(items []string, n int) string {
	if len(items) <= n {
		return strings.Join(items, ", ")
	}
	return fmt.Sprintf("%s, +%d more", strings.Join(items[:n], ", "), len(items)-n)
}

func joinNonEmpty(sep string, parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, s := range parts {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return "-"
	}
	return strings.Join(out, sep)
}

func parenthesize(s string, keep bool) string {
	if !keep {
		return ""
	}
	return "(" + s + ")"
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}
