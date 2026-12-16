package views

import (
	"math"
	"strconv"
)

// ipv4UsableSize is the number of assignable host addresses of an IPv4
// prefix, the IPAM rule: /32 = 1, /31 = 2 (RFC 3021 point-to-point, no
// network/broadcast), otherwise size - 2. Out-of-range lengths count 0.
func ipv4UsableSize(prefixLen int) int64 {
	switch {
	case prefixLen < 0 || prefixLen > 32:
		return 0
	case prefixLen == 32:
		return 1
	case prefixLen == 31:
		return 2
	default:
		return (int64(1) << (32 - prefixLen)) - 2
	}
}

// v4SubnetUse is a top-level IPv4 subnet with its range-aware facts: the
// number of usable addresses (the owned ranges when the subnet declares any,
// the usable host range otherwise) and of the addresses already consumed
// (recorded rows in that space, plus the gateway when it is not recorded).
type v4SubnetUse struct {
	Usable   int64
	Consumed int64
}

// ipv4Totals sums the usable size and free space of top-level subnets with
// the /ipam/summary rule (free never below 0 per subnet; utilisation =
// (usable - free) / usable, two decimals), so the dashboard matches the IPAM
// page. v4_size is the usable size, hence v4_used + v4_free = v4_size. The
// IPv4 space is at most 2^32, so int64 cannot overflow; sizes are decimal
// strings per the contract.
func ipv4Totals(subnets []v4SubnetUse) OverviewIPAM {
	var usable, free int64
	for _, s := range subnets {
		usable += s.Usable
		free += max(s.Usable-max(s.Consumed, 0), 0)
	}
	used := usable - free
	pct := 0.0
	if usable > 0 {
		pct = math.Round(float64(used)*100/float64(usable)*100) / 100
	}
	return OverviewIPAM{
		V4Size:         strconv.FormatInt(usable, 10),
		V4Used:         used,
		V4Free:         strconv.FormatInt(free, 10),
		UtilizationPct: pct,
	}
}
