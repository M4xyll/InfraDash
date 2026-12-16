package ipam

import (
	"math"
	"math/big"
	"net/netip"
)

// usageCounts are the facts the database provides about the recorded
// addresses inside a subnet (by containment, so addresses of nested subnets
// count towards their parents too).
type usageCounts struct {
	Assigned   int
	Reserved   int
	DHCP       int
	Deprecated int
	// Whether a row exists at the network / broadcast / gateway address.
	NetworkRecorded   bool
	BroadcastRecorded bool
	GatewayRecorded   bool
}

// total is the number of recorded rows inside the subnet.
func (c usageCounts) total() int { return c.Assigned + c.Reserved + c.DHCP + c.Deprecated }

// usageResult is the computed usage of one subnet (or of a set of disjoint
// subnets once summed). NotOurs is only set for subnets that own ranges.
type usageResult struct {
	Size       *big.Int
	Usable     *big.Int
	Free       *big.Int
	NotOurs    *big.Int
	Assigned   int
	Reserved   int
	DHCP       int
	Deprecated int
}

func newUsageResult() usageResult {
	return usageResult{Size: new(big.Int), Usable: new(big.Int), Free: new(big.Int)}
}

// computeUsage derives the usage of p:
//
//	free = usable - recorded rows inside the usable range
//	            - (gateway usable and not recorded ? 1 : 0)
//
// Rows recorded on the excluded network/broadcast addresses are counted by
// status but do not consume usable space.
func computeUsage(p netip.Prefix, gateway *netip.Addr, c usageCounts) usageResult {
	r := usableRange(p)
	inRange := c.total()
	if c.NetworkRecorded && excludesNetwork(p) {
		inRange--
	}
	if c.BroadcastRecorded && excludesBroadcast(p) {
		inRange--
	}
	if gateway != nil && r.contains(*gateway) && !c.GatewayRecorded {
		inRange++
	}
	free := new(big.Int).Sub(r.Count, big.NewInt(int64(inRange)))
	if free.Sign() < 0 {
		free.SetInt64(0)
	}
	return usageResult{
		Size:       prefixSize(p),
		Usable:     new(big.Int).Set(r.Count),
		Free:       free,
		Assigned:   c.Assigned,
		Reserved:   c.Reserved,
		DHCP:       c.DHCP,
		Deprecated: c.Deprecated,
	}
}

// add accumulates o into u (used for family totals of disjoint subnets).
func (u *usageResult) add(o usageResult) {
	u.Size.Add(u.Size, o.Size)
	u.Usable.Add(u.Usable, o.Usable)
	u.Free.Add(u.Free, o.Free)
	if o.NotOurs != nil {
		if u.NotOurs == nil {
			u.NotOurs = new(big.Int)
		}
		u.NotOurs.Add(u.NotOurs, o.NotOurs)
	}
	u.Assigned += o.Assigned
	u.Reserved += o.Reserved
	u.DHCP += o.DHCP
	u.Deprecated += o.Deprecated
}

// withRanges restricts a base usage to the owned ranges of the subnet: the
// usable space is the ranges, the free space is what is left inside them, and
// the addresses of the usable range outside every range are "not ours".
// inRange holds the recorded rows inside the ranges; gwRecorded whether a row
// exists at the gateway address (an unrecorded gateway inside a range still
// consumes one address, like in the base usage).
func (u usageResult) withRanges(owned []addrRange, gateway *netip.Addr, inRange usageCounts, gwRecorded bool) usageResult {
	ownedUsable := new(big.Int)
	for _, r := range owned {
		ownedUsable.Add(ownedUsable, r.count())
	}
	free := new(big.Int).Set(ownedUsable)
	free.Sub(free, big.NewInt(int64(inRange.total())))
	if gateway != nil && inRanges(owned, *gateway) && !gwRecorded {
		free.Sub(free, big.NewInt(1))
	}
	if free.Sign() < 0 {
		free.SetInt64(0)
	}
	notOurs := new(big.Int).Sub(u.Usable, ownedUsable)
	if notOurs.Sign() < 0 {
		notOurs.SetInt64(0)
	}
	out := u
	out.Usable = ownedUsable
	out.Free = free
	out.NotOurs = notOurs
	return out
}

// utilizationPct is (usable - free) / usable * 100 rounded to two decimals,
// 0 when nothing is usable.
func (u usageResult) utilizationPct() float64 {
	if u.Usable.Sign() <= 0 {
		return 0
	}
	used := new(big.Int).Sub(u.Usable, u.Free)
	pct, _ := new(big.Rat).SetFrac(new(big.Int).Mul(used, big.NewInt(100)), u.Usable).Float64()
	return math.Round(pct*100) / 100
}

// toAPI renders the usage of one subnet.
func (u usageResult) toAPI() SubnetUsage {
	out := SubnetUsage{
		Size:           u.Size.String(),
		Assigned:       u.Assigned,
		Reserved:       u.Reserved,
		DHCP:           u.DHCP,
		Deprecated:     u.Deprecated,
		Free:           u.Free.String(),
		UtilizationPct: u.utilizationPct(),
	}
	if u.NotOurs != nil && u.NotOurs.Sign() > 0 {
		out.NotOurs = u.NotOurs.String()
	}
	return out
}

// toFamily renders the per-family totals of the summary.
func (u usageResult) toFamily() FamilyUsage {
	out := FamilyUsage{
		Size:           u.Size.String(),
		Assigned:       u.Assigned,
		Reserved:       u.Reserved,
		DHCP:           u.DHCP,
		Free:           u.Free.String(),
		UtilizationPct: u.utilizationPct(),
	}
	if u.NotOurs != nil && u.NotOurs.Sign() > 0 {
		out.NotOurs = u.NotOurs.String()
	}
	return out
}
