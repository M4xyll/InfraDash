package collector

import (
	"strings"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
)

// unlimitedMemory is above any real memory limit: cgroup v1 reports
// "unlimited" as a value close to 2^63.
const unlimitedMemory = 1 << 62

// containerSample is the baseline kept for a container between two ticks.
// one-shot stats leave precpu_stats empty, so CPU usage (like the network and
// block I/O rates) is computed against the agent's previous sample.
type containerSample struct {
	at          time.Time
	cpuTotal    uint64
	systemTotal uint64
	net         counterPair // rx, tx bytes summed over the container's networks
	blk         counterPair // read, write bytes
}

// newContainerSample extracts the cumulative counters of a stats answer. The
// daemon's read timestamp is preferred over the local clock: it is when the
// counters were actually sampled.
func newContainerSample(s *dockerStats, now time.Time) containerSample {
	at := s.Read
	if at.IsZero() || at.Year() < 2000 {
		at = now
	}
	return containerSample{
		at:          at,
		cpuTotal:    s.CPUStats.CPUUsage.TotalUsage,
		systemTotal: s.CPUStats.SystemUsage,
		net:         sumNetworks(s.Networks),
		blk:         sumBlkio(s.BlkioStats.IOServiceBytesRecursive),
	}
}

// containerReport builds the live report of a running container from its
// stats and the previous sample (nil on the first tick), and returns the
// sample to keep for the next tick.
func containerReport(ref, state string, s *dockerStats, prev *containerSample, now time.Time) (protocol.GuestReport, containerSample) {
	cur := newContainerSample(s, now)
	rep := protocol.GuestReport{
		ExternalRef: ref,
		State:       state,
		MemoryUsed:  dockerMemoryUsed(s.MemoryStats),
		MemoryTotal: s.MemoryStats.Limit,
	}
	if rep.MemoryTotal >= unlimitedMemory {
		rep.MemoryTotal = 0
	}

	switch {
	case s.PreCPUStats.SystemUsage > 0:
		// Daemons that ignore one-shot fill precpu_stats themselves.
		rep.CPUPercent = dockerCPUPercent(s.PreCPUStats.CPUUsage.TotalUsage, s.PreCPUStats.SystemUsage, s.CPUStats)
	case prev != nil:
		rep.CPUPercent = dockerCPUPercent(prev.cpuTotal, prev.systemTotal, s.CPUStats)
	}
	if prev != nil {
		elapsed := cur.at.Sub(prev.at)
		rep.NetRxBps, rep.NetTxBps = pairRates(prev.net, cur.net, elapsed)
		rep.DiskReadBps, rep.DiskWriteBps = pairRates(prev.blk, cur.blk, elapsed)
	}
	return rep, cur
}

// dockerCPUPercent applies the docker CLI formula:
// (cpu_delta / system_delta) × online_cpus × 100, so 100 % is one full CPU
// and a container using 4 cores shows 400 %. Counter resets yield 0; the
// result is clamped to [0, online_cpus × 100].
func dockerCPUPercent(prevTotal, prevSystem uint64, cur dockerCPUStats) float64 {
	if cur.CPUUsage.TotalUsage < prevTotal || cur.SystemUsage <= prevSystem || prevSystem == 0 {
		return 0
	}
	cpuDelta := float64(cur.CPUUsage.TotalUsage - prevTotal)
	sysDelta := float64(cur.SystemUsage - prevSystem)
	online := float64(cur.OnlineCPUs)
	if online == 0 {
		online = float64(len(cur.CPUUsage.PercpuUsage))
	}
	if online == 0 {
		online = 1
	}
	return clampPercent(cpuDelta/sysDelta*online*100, online*100)
}

// dockerMemoryUsed mirrors "docker stats": usage minus the inactive page
// cache, which the kernel reclaims under pressure. cgroup v2 reports
// "inactive_file", cgroup v1 "total_inactive_file".
func dockerMemoryUsed(m dockerMemoryStats) uint64 {
	inactive, ok := m.Stats["inactive_file"]
	if !ok {
		inactive = m.Stats["total_inactive_file"]
	}
	if inactive > m.Usage {
		return m.Usage
	}
	return m.Usage - inactive
}

func sumNetworks(nets map[string]dockerNetStats) counterPair {
	var out counterPair
	for _, n := range nets {
		out.a = saturatingAdd(out.a, n.RxBytes)
		out.b = saturatingAdd(out.b, n.TxBytes)
	}
	return out
}

func sumBlkio(entries []dockerBlkioEntry) counterPair {
	var out counterPair
	for _, e := range entries {
		switch strings.ToLower(e.Op) {
		case "read":
			out.a = saturatingAdd(out.a, e.Value)
		case "write":
			out.b = saturatingAdd(out.b, e.Value)
		}
	}
	return out
}
