package ipam

import (
	"context"
	"net/netip"

	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// createRange records a new owned range of a subnet.
func (m *Module) createRange(ctx context.Context, subnetID string, in *rangeCreateRequest) ([]SubnetRange, error) {
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		// The subnet row lock serialises with allocations, which walk the
		// ranges of the subnet they allocate from.
		sub, err := lockSubnet(ctx, tx, subnetID, lockForWrite)
		if err != nil {
			return err
		}
		p, err := parsePrefix(sub.CIDR)
		if err != nil {
			return err
		}
		first, err := parseAddr(in.First)
		if err != nil {
			return httpx.FieldError("first", "must be an IP address")
		}
		last, err := parseAddr(in.Last)
		if err != nil {
			return httpx.FieldError("last", "must be an IP address")
		}
		v := httpx.NewValidator()
		if ipVersion(first) != ipVersion(last) {
			v.Check(false, "last", "must be in the same family as first")
		} else if first.Compare(last) > 0 {
			v.Check(false, "last", "must be greater than or equal to first")
		}
		if ipVersion(first) != ipVersion(p.Addr()) {
			v.Check(false, "first", "must be inside the subnet")
		}
		if err := v.Err(); err != nil {
			return err
		}
		// Ranges live inside the usable host range: the network, broadcast
		// and anycast addresses keep their structural meaning either way.
		usable := usableRange(p)
		v2 := httpx.NewValidator()
		v2.Check(usable.contains(first), "first", "must be inside the usable range of the subnet")
		v2.Check(usable.contains(last), "last", "must be inside the usable range of the subnet")
		if err := v2.Err(); err != nil {
			return err
		}
		vd := httpx.NewValidator()
		description := validateText(vd, "description", in.Description, maxDescriptionLength, true)
		if err := vd.Err(); err != nil {
			return err
		}
		if n, err := countRanges(ctx, tx, subnetID); err != nil {
			return err
		} else if n >= maxRangesPerSubnet {
			return httpx.Conflict("This subnet already has the maximum number of ranges")
		}
		r := addrRange{First: first, Last: last}
		id, ok, err := insertRange(ctx, tx, subnetID, r, description)
		if err != nil {
			return err
		}
		if !ok {
			return httpx.Conflict("This range overlaps an existing range of the subnet")
		}
		m.auditSubnet(ctx, "ipam.range.create", subnetID, map[string]any{
			"range_id": id, "first": first.String(), "last": last.String(),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return listRanges(ctx, m.pool, subnetID)
}

// deleteRange removes one owned range; the recorded addresses it covered stay.
func (m *Module) deleteRange(ctx context.Context, subnetID, rangeID string) error {
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		if _, _, err := subnetBasics(ctx, tx, subnetID); err != nil {
			return err
		}
		ok, err := deleteRange(ctx, tx, subnetID, rangeID)
		if err != nil {
			return err
		}
		if !ok {
			return httpx.NotFound("Range")
		}
		m.auditSubnet(ctx, "ipam.range.delete", subnetID, map[string]any{"range_id": rangeID})
		return nil
	})
	return err
}

// rangesHost converts the stored ranges of a subnet to Go form.
func rangesHost(rs []SubnetRange) []addrRange {
	out := make([]addrRange, 0, len(rs))
	for _, r := range rs {
		first, err1 := parseAddr(r.First)
		last, err2 := parseAddr(r.Last)
		if err1 != nil || err2 != nil || first.Compare(last) > 0 {
			continue // a stored range is always valid; skip defensively
		}
		out = append(out, addrRange{First: first, Last: last})
	}
	return out
}

// allocateCandidates returns the ranges allocation walks: the stored ranges
// when the subnet owns some, the whole usable range otherwise.
func allocateCandidates(owned []addrRange, usable hostRange) []hostRange {
	if len(owned) == 0 {
		return []hostRange{usable}
	}
	out := make([]hostRange, 0, len(owned))
	for _, r := range owned {
		out = append(out, r.hostRange())
	}
	return out
}

// inRanges reports whether a belongs to at least one owned range (always true
// when the subnet owns none).
func inRanges(owned []addrRange, a netip.Addr) bool {
	if len(owned) == 0 {
		return true
	}
	for _, r := range owned {
		if r.contains(a) {
			return true
		}
	}
	return false
}
