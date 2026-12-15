package db

import "context"

// IPAMLinkLockNS is the advisory lock namespace (two-int4 key space, distinct
// from single-bigint keys) guarding the IPAM subnet structure against address
// linking. Subnet creation and deletion re-link addresses and take it
// exclusively; every writer of ip_addresses.subnet_id (IPAM address routes
// and discovery) takes it shared, so an address is never linked to a subnet
// being deleted nor to a parent while a more specific subnet is being created.
const IPAMLinkLockNS int32 = 0x49504d01 // "IPM\x01"

// LockIPAMLinksShared takes the IPAM link lock in shared mode until the end
// of the transaction: many address writers may run together, but none while
// a subnet is created or deleted.
func LockIPAMLinksShared(ctx context.Context, q Querier) error {
	_, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock_shared($1, 0)`, IPAMLinkLockNS)
	return err
}

// LockIPAMLinksExclusive takes the IPAM link lock exclusively until the end
// of the transaction (subnet creation and deletion).
func LockIPAMLinksExclusive(ctx context.Context, q Querier) error {
	_, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock($1, 0)`, IPAMLinkLockNS)
	return err
}
