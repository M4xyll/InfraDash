package discovery

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/pkg/protocol"
)

// slowInventory is the duration above which a reconciliation is logged as a
// warning (it holds row locks on the node and its guests meanwhile).
const slowInventory = time.Second

func validateID(id string) error {
	if _, err := uuid.Parse(id); err != nil {
		return fmt.Errorf("%w: asset id is not a UUID", ErrInvalidArgument)
	}
	return nil
}

func (r *Reconciler) applyInventory(ctx context.Context, assetID string, inv *protocol.Inventory, opts ApplyOptions) (*Result, error) {
	if inv == nil {
		return nil, fmt.Errorf("%w: nil inventory", ErrInvalidArgument)
	}
	if err := validateID(assetID); err != nil {
		return nil, err
	}
	start := time.Now()
	var cs *changeSet
	err := db.WithTx(ctx, r.db, func(tx pgx.Tx) error {
		cs = newChangeSet()
		return r.applyInventoryTx(ctx, tx, assetID, inv, opts, cs)
	})
	if err != nil {
		return nil, err
	}
	r.publish(cs)
	res := cs.result()
	level := r.log.Debug
	if d := time.Since(start); d > slowInventory {
		level = r.log.Warn
	}
	level("discovery: inventory applied", "asset_id", assetID, "reporter", opts.Reporter,
		"duration", time.Since(start), "guests", len(inv.Guests), "containers", len(inv.Containers),
		"created", len(res.Created), "updated", len(res.Updated), "deleted", len(res.Deleted))
	return res, nil
}

// applyInventoryTx runs agent-protocol.md §6 in order. Each section is gated
// by its ApplyOptions flag (sections the reporter cannot observe) or its
// *_complete flag (a failed collector must not wipe what it did not see).
func (r *Reconciler) applyInventoryTx(ctx context.Context, tx pgx.Tx, assetID string, inv *protocol.Inventory, opts ApplyOptions, cs *changeSet) error {
	rep, err := lockReportingAsset(ctx, tx, assetID)
	if err != nil {
		return err
	}
	if !opts.SkipHostFacts {
		changed, err := r.applyHostFacts(ctx, tx, rep, inv, opts)
		if err != nil {
			return fmt.Errorf("host facts: %w", err)
		}
		if changed {
			cs.update(rep.ID, rep.Kind)
		}
	}
	if !opts.SkipInterfaces {
		if err := replaceInterfaces(ctx, tx, rep.ID, inv.Interfaces); err != nil {
			return fmt.Errorf("interfaces: %w", err)
		}
	}
	if !opts.SkipFilesystems {
		if err := replaceFilesystems(ctx, tx, rep.ID, inv.Filesystems); err != nil {
			return fmt.Errorf("filesystems: %w", err)
		}
		if err := updateBackupTargets(ctx, tx, rep.ID, inv.Filesystems); err != nil {
			return fmt.Errorf("backup targets: %w", err)
		}
	}
	// Proxmox data (guests, storages, disks) is only accepted within the
	// reporter's bound identity; containers and host-local pools are
	// namespaced with its asset id. Neither can touch another host's rows.
	bind := reporterBinding(rep, proxmoxNodeRef(inv), opts)
	guests := acceptedGuests(bind, inv.Guests)
	r.logRefused(rep, bind, inv, len(guests))
	// Containers have no children; anything else may host containers.
	hosts := rep.Kind == "server" || rep.Kind == "vm"
	if bind.ok() && inv.GuestsComplete {
		if err := r.reconcileGuests(ctx, tx, rep, guests, cs); err != nil {
			return fmt.Errorf("guests: %w", err)
		}
	}
	// The Proxmox API cannot see Docker: a proxmox reporter never reconciles
	// (deletes) the containers an agent reported for the same node.
	if hosts && inv.ContainersComplete && opts.Reporter != SourceProxmox {
		if err := r.reconcileContainers(ctx, tx, rep, inv, cs); err != nil {
			return fmt.Errorf("containers: %w", err)
		}
	}
	if inv.StorageComplete {
		if err := reconcilePools(ctx, tx, rep, bind, inv.StoragePools, poolSourcesOwned(bind, opts)); err != nil {
			return fmt.Errorf("storage pools: %w", err)
		}
		if bind.ok() {
			if err := reconcileAllocations(ctx, tx, rep, bind, guests, inv.GuestsComplete); err != nil {
				return fmt.Errorf("storage allocations: %w", err)
			}
		}
	}
	if !opts.SkipIPs {
		if err := r.applyIPs(ctx, tx, rep, bind, inv, guests, opts); err != nil {
			return fmt.Errorf("ip addresses: %w", err)
		}
	}
	return nil
}

// applyIPs reconciles host addresses (unless interfaces are skipped: the
// reporter cannot see them) and the addresses of the accepted guests placed
// under the reporting asset.
func (r *Reconciler) applyIPs(ctx context.Context, tx pgx.Tx, rep *reportingAsset, bind binding, inv *protocol.Inventory,
	guests []protocol.Guest, opts ApplyOptions) error {
	guestIDs := map[string]string{}
	if bind.ok() {
		refs := make([]string, 0, len(guests))
		for _, g := range guests {
			if len(g.IPAddresses) > 0 {
				refs = append(refs, g.ExternalRef)
			}
		}
		var err error
		if guestIDs, err = guestIDsUnder(ctx, tx, rep.ID, refs); err != nil {
			return err
		}
	}
	return reconcileIPs(ctx, tx, rep, bind, planIPs(rep, inv, !opts.SkipInterfaces, guestIDs))
}

// poolSourcesOwned lists the pool sources a reporter is authoritative for,
// i.e. whose absent pools it may delete. The agentless integration only sees
// Proxmox storages, an agent sees its ZFS pools and, when it is bound to its
// node's Proxmox identity, the node's storages: two reporters of the same
// node then never delete each other's pools.
func poolSourcesOwned(bind binding, opts ApplyOptions) []string {
	switch {
	case opts.Reporter == SourceProxmox && bind.ok():
		return []string{SourceProxmox}
	case opts.Reporter == SourceProxmox:
		return []string{}
	case bind.ok():
		return []string{SourceAgent, SourceProxmox}
	}
	return []string{SourceAgent}
}
