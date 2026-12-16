package ipam

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// summary aggregates IPAM usage per family over the top-level subnets (they
// are disjoint, so nested subnets are not counted twice). Everything is read
// in one repeatable-read snapshot so the numbers are mutually consistent.
func (m *Module) summary(ctx context.Context) (Summary, error) {
	var out Summary
	err := pgx.BeginTxFunc(ctx, m.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly},
		func(tx pgx.Tx) error {
			tops, err := listTopLevelUsage(ctx, tx)
			if err != nil {
				return err
			}
			v4, v6 := newUsageResult(), newUsageResult()
			for _, t := range tops {
				u := computeUsage(t.Prefix, t.Gateway, t.Counts)
				if len(t.Ranges) > 0 {
					u = u.withRanges(t.Ranges, t.Gateway, t.InRanges, t.Counts.GatewayRecorded)
				}
				if t.Prefix.Addr().Is4() {
					v4.add(u)
				} else {
					v6.add(u)
				}
			}
			out.V4, out.V6 = v4.toFamily(), v6.toFamily()
			out.Subnets, out.Addresses, out.PublicV4Assigned, err = summaryCounts(ctx, tx)
			return err
		})
	return out, err
}
