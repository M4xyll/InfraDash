package ipam

import (
	"math/big"
	"net/netip"
	"time"
)

// maxRangesPerSubnet bounds the owned ranges of one subnet.
const maxRangesPerSubnet = 64

// SubnetRange is one owned range of a subnet (docs/api.md §4): when a subnet
// has ranges, only the addresses inside them are ours to hand out.
type SubnetRange struct {
	ID          string    `json:"id"`
	First       string    `json:"first"`
	Last        string    `json:"last"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

// rangeCreateRequest is the body of POST /ipam/subnets/{id}/ranges.
type rangeCreateRequest struct {
	First       string `json:"first"`
	Last        string `json:"last"`
	Description string `json:"description"`
}

// addrRange is an inclusive address range in Go form, comparable with the
// arithmetic of ipmath.go.
type addrRange struct {
	First netip.Addr
	Last  netip.Addr
}

// contains reports whether a is inside r (both ends included).
func (r addrRange) contains(a netip.Addr) bool {
	return a.BitLen() == r.First.BitLen() && r.First.Compare(a) <= 0 && a.Compare(r.Last) <= 0
}

// count is the number of addresses of r.
func (r addrRange) count() *big.Int {
	return new(big.Int).Add(addrOffset(r.First, r.Last), big.NewInt(1))
}

// hostRange adapts r to the walker of ipmath.go.
func (r addrRange) hostRange() hostRange {
	return hostRange{First: r.First, Last: r.Last, Count: r.count()}
}
