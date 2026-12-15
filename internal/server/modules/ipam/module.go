// Package ipam implements IP address management (docs/api.md §4): subnets
// with computed usage and nesting, recorded addresses, the IPv4 slot grid,
// free address listing and concurrency-safe allocation.
//
// Invariants maintained here (the schema cannot express them):
//   - ip_addresses.subnet_id always points to the most specific subnet
//     containing the address (NULL when none): creating a subnet re-links the
//     addresses it now owns, deleting one hands its addresses to the next most
//     specific subnet before the cascade removes the orphans;
//   - at most one primary address per asset and IP family (the partial unique
//     index is the backstop; the previous primary is unset in the same
//     transaction);
//   - "free" addresses are implicit: every usable host address without a row.
//
// Subnet structure changes take an exclusive transaction-scoped advisory lock
// (db.IPAMLinkLockNS) and address writes (discovery included) take it shared,
// so an address can never be linked to a subnet that is being created or
// deleted concurrently.
package ipam

import (
	"context"
	"errors"
	"io"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/core"
)

// auditLogger is the subset of *audit.Logger used by this module.
type auditLogger interface {
	Log(ctx context.Context, e audit.Entry)
}

// Module is the IPAM module.
type Module struct {
	pool  *pgxpool.Pool
	audit auditLogger
	log   *slog.Logger
}

var _ core.Module = (*Module)(nil)

// New creates the IPAM module.
func New(d *core.Deps) (*Module, error) {
	if d == nil || d.DB == nil || d.Audit == nil {
		return nil, errors.New("ipam: missing dependencies (DB and Audit are required)")
	}
	log := d.Log
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Module{pool: d.DB, audit: d.Audit, log: log}, nil
}

// Name implements core.Module.
func (m *Module) Name() string { return "ipam" }
