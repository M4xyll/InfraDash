package collector

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	psnet "github.com/shirou/gopsutil/v4/net"

	"github.com/infradash/infradash/pkg/protocol"
)

// netCollector reads interfaces and turns their cumulative counters into
// rates between two successive samples.
type netCollector struct {
	sys      sysfs
	procRoot string
	now      func() time.Time

	mu     sync.Mutex
	prev   map[string]counterPair
	prevAt time.Time
}

func newNetCollector(procRoot, sysRoot string, now func() time.Time) *netCollector {
	return &netCollector{sys: sysfs{root: sysRoot}, procRoot: procRoot, now: now}
}

// uplinks returns the interfaces whose traffic is the host's external traffic.
func (n *netCollector) uplinks() (map[string]bool, error) {
	routes, err := DefaultRouteInterfaces(n.procRoot)
	if err != nil {
		return map[string]bool{}, err
	}
	set := map[string]bool{}
	for _, name := range ResolveUplinks(routes, n.sys.bridgePorts) {
		set[name] = true
	}
	return set, nil
}

// netSample is the outcome of one counters read.
type netSample struct {
	interfaces []protocol.InterfaceMetrics
	rxBps      uint64 // sum over uplinks
	txBps      uint64
}

// sample reads every interface's counters and computes rates since the
// previous call (0 on the first call and after a counter reset).
func (n *netCollector) sample(ctx context.Context) (netSample, error) {
	counters, err := psnet.IOCountersWithContext(ctx, true)
	if err != nil {
		return netSample{}, err
	}
	uplinks, uplinkErr := n.uplinks()
	now := n.now()

	cur := make(map[string]counterPair, len(counters))
	for _, c := range counters {
		if c.Name != "lo" && validIfaceName(c.Name) {
			cur[c.Name] = counterPair{a: c.BytesRecv, b: c.BytesSent}
		}
	}
	n.mu.Lock()
	prev, prevAt := n.prev, n.prevAt
	n.prev, n.prevAt = cur, now
	n.mu.Unlock()

	var elapsed time.Duration
	if !prevAt.IsZero() {
		elapsed = now.Sub(prevAt)
	}
	out := netSample{interfaces: make([]protocol.InterfaceMetrics, 0, len(cur))}
	for name, c := range cur {
		m := protocol.InterfaceMetrics{Name: name, RxBytes: c.a, TxBytes: c.b, IsUplink: uplinks[name]}
		if p, ok := prev[name]; ok {
			m.RxBps, m.TxBps = pairRates(p, c, elapsed)
		}
		if m.IsUplink {
			out.rxBps = saturatingAdd(out.rxBps, m.RxBps)
			out.txBps = saturatingAdd(out.txBps, m.TxBps)
		}
		out.interfaces = append(out.interfaces, m)
	}
	out.interfaces = capInterfaceMetrics(out.interfaces, protocol.MaxInterfaces)
	return out, uplinkErr
}

// prime records a baseline so the first real sample has meaningful rates.
func (n *netCollector) prime(ctx context.Context) {
	_, _ = n.sample(ctx)
}

// interfaces lists the non-loopback interfaces with their addresses.
func (n *netCollector) interfaces(ctx context.Context) ([]protocol.NetInterface, error) {
	list, err := psnet.InterfacesWithContext(ctx)
	if err != nil {
		return []protocol.NetInterface{}, err
	}
	uplinks, uplinkErr := n.uplinks()
	out := make([]protocol.NetInterface, 0, len(list))
	for _, it := range list {
		if hasFlag(it.Flags, "loopback") || !validIfaceName(it.Name) {
			continue
		}
		addrs := make([]string, 0, len(it.Addrs))
		for _, a := range it.Addrs {
			addrs = appendUniqueString(addrs, a.Addr)
		}
		sort.Strings(addrs)
		out = append(out, protocol.NetInterface{
			Name:      it.Name,
			MAC:       normalizeMAC(it.HardwareAddr),
			Addresses: addrs,
			MTU:       it.MTU,
			SpeedMbps: n.sys.speedMbps(it.Name),
			IsUp:      hasFlag(it.Flags, "up") && n.operUp(it.Name),
			IsUplink:  uplinks[it.Name],
			IsVirtual: IsVirtualInterface(it.Name, n.sys.hasDevice(it.Name)),
		})
	}
	return capInterfaces(out, protocol.MaxInterfaces), uplinkErr
}

// operUp reports whether the link is operationally usable. Tunnels and some
// virtual drivers report "unknown" while working, so only explicit down
// states count as down.
func (n *netCollector) operUp(name string) bool {
	data, err := os.ReadFile(filepath.Join(n.sys.root, "class/net", name, "operstate"))
	if err != nil {
		return true
	}
	switch strings.TrimSpace(string(data)) {
	case "down", "lowerlayerdown", "notpresent", "dormant":
		return false
	}
	return true
}

func hasFlag(flags []string, want string) bool {
	for _, f := range flags {
		if f == want {
			return true
		}
	}
	return false
}

// normalizeMAC returns a lower-case colon-separated MAC, "" for none.
func normalizeMAC(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "00:00:00:00:00:00" {
		return ""
	}
	return strings.ReplaceAll(s, "-", ":")
}

// capInterfaceMetrics keeps at most max entries, uplinks first, sorted by name.
func capInterfaceMetrics(list []protocol.InterfaceMetrics, max int) []protocol.InterfaceMetrics {
	sort.Slice(list, func(i, j int) bool {
		if list[i].IsUplink != list[j].IsUplink {
			return list[i].IsUplink
		}
		return list[i].Name < list[j].Name
	})
	if len(list) > max {
		list = list[:max]
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list
}

// capInterfaces keeps at most max entries, preferring uplinks, then physical
// interfaces, then virtual ones; the result is sorted by name.
func capInterfaces(list []protocol.NetInterface, max int) []protocol.NetInterface {
	rank := func(i protocol.NetInterface) int {
		switch {
		case i.IsUplink:
			return 0
		case !i.IsVirtual:
			return 1
		default:
			return 2
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if ri, rj := rank(list[i]), rank(list[j]); ri != rj {
			return ri < rj
		}
		return list[i].Name < list[j].Name
	})
	if len(list) > max {
		list = list[:max]
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list
}
