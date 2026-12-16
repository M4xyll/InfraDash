package ipam

import (
	"context"
	"net/netip"

	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// maxAllocateAttempts bounds the retries when the picked address is taken by
// a concurrent manual creation (POST /ipam/addresses does not lock subnets).
const maxAllocateAttempts = 8

// allocate records the first free usable address of the subnet.
// Concurrent allocations in the same subnet serialise on the subnet row
// (SELECT … FOR NO KEY UPDATE, see lockSubnet): each one walks the addresses
// committed by the previous ones, so two requests never receive the same
// address.
func (m *Module) allocate(ctx context.Context, subnetID string, in *allocateRequest) (IPAddress, error) {
	f, err := addressFieldsFromAllocate(in)
	if err != nil {
		return IPAddress{}, err
	}
	var (
		id    string
		cidr  string
		unset []string
	)
	err = db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		if err := lockLinksShared(ctx, tx); err != nil {
			return err
		}
		sub, err := lockSubnet(ctx, tx, subnetID, lockForWrite)
		if err != nil {
			return err
		}
		p, err := parsePrefix(sub.CIDR)
		if err != nil {
			return err
		}
		cidr, f.Version = p.String(), ipVersion(p.Addr())
		if err := requireAsset(ctx, tx, f.AssetID); err != nil {
			return err
		}
		if unset, err = claimPrimary(ctx, tx, f, ""); err != nil {
			return err
		}
		reserved, err := subnetReserved(ctx, tx, p, gatewayAddr(sub.Gateway))
		if err != nil {
			return err
		}
		owned, err := m.ownedRanges(ctx, tx, subnetID)
		if err != nil {
			return err
		}
		id, err = insertFirstFree(ctx, tx, allocateCandidates(owned, usableRange(p)), reserved, &f)
		return err
	})
	if err != nil {
		return IPAddress{}, err
	}
	meta := addressAuditMeta(f, nil, unset, false)
	meta["allocated_from"] = cidr
	m.auditAddress(ctx, "ipam.address.allocate", id, meta)
	return getAddress(ctx, m.pool, id)
}

// insertFirstFree picks the first free address of the candidate ranges (the
// owned ranges of the subnet, or its whole usable range) that is not reserved
// (its gateway, the network/broadcast/gateway of nested subnets) and inserts
// f there, linked to its most specific subnet.
func insertFirstFree(ctx context.Context, tx pgx.Tx, candidates []hostRange, reserved reservedAddrs, f *addressFields) (string, error) {
	for range maxAllocateAttempts {
		first, last := boundsOf(candidates)
		free, err := firstFreeAcross(candidates, 1, takenAddrs(ctx, tx, first, last), reserved)
		if err != nil {
			return "", err
		}
		if len(free) == 0 {
			return "", httpx.Conflict("No free address left in this subnet")
		}
		f.Address = free[0].String()
		linked, err := mostSpecificSubnet(ctx, tx, f.Address)
		if err != nil {
			return "", err
		}
		id, inserted, err := insertAddress(ctx, tx, *f, linked)
		if err != nil {
			return "", mapWriteError(err)
		}
		if inserted {
			return id, nil
		}
	}
	return "", httpx.Conflict("The subnet is changing too fast to allocate an address; retry")
}

// boundsOf returns the smallest range covering every candidate (for the
// recorded-address stream of the walk).
func boundsOf(candidates []hostRange) (netip.Addr, netip.Addr) {
	first, last := candidates[0].First, candidates[0].Last
	for _, r := range candidates[1:] {
		if r.First.Compare(first) < 0 {
			first = r.First
		}
		if r.Last.Compare(last) > 0 {
			last = r.Last
		}
	}
	return first, last
}

// gatewayAddr parses a stored gateway (nil when unset).
func gatewayAddr(s *string) *netip.Addr {
	if s == nil {
		return nil
	}
	a, err := parseAddr(*s)
	if err != nil {
		return nil
	}
	return &a
}
