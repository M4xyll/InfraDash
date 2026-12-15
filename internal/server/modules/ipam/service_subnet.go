package ipam

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

func (m *Module) auditSubnet(ctx context.Context, action, id string, meta map[string]any) {
	m.audit.Log(ctx, audit.Entry{Action: action, TargetType: "subnet", TargetID: id, Metadata: meta})
}

// checkSubnetRefs turns dangling location / routed-to references into field
// errors (the foreign keys are the backstop for concurrent deletions).
func checkSubnetRefs(ctx context.Context, q db.Querier, f subnetFields, changed []string) error {
	v := httpx.NewValidator()
	if f.LocationID != nil && (changed == nil || slices.Contains(changed, "location_id")) {
		ok, err := locationExists(ctx, q, *f.LocationID)
		if err != nil {
			return err
		}
		v.Check(ok, "location_id", "does not exist")
	}
	if f.RoutedToAssetID != nil && (changed == nil || slices.Contains(changed, "routed_to_asset_id")) {
		ok, err := lockAssetKey(ctx, q, *f.RoutedToAssetID)
		if err != nil {
			return err
		}
		v.Check(ok, "routed_to_asset_id", "does not exist")
	}
	return v.Err()
}

// createSubnet creates a subnet and re-links the existing addresses it now
// most specifically contains.
func (m *Module) createSubnet(ctx context.Context, in *subnetCreateRequest) (Subnet, error) {
	f, _, err := subnetFieldsFromCreate(in)
	if err != nil {
		return Subnet{}, err
	}
	var (
		id       string
		relinked int64
	)
	err = db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		if err := lockLinksExclusive(ctx, tx); err != nil {
			return err
		}
		if err := checkSubnetRefs(ctx, tx, f, nil); err != nil {
			return err
		}
		var err error
		if id, err = insertSubnet(ctx, tx, f); err != nil {
			return mapWriteError(err)
		}
		relinked, err = relinkIntoSubnet(ctx, tx, id, f.CIDR)
		return err
	})
	if err != nil {
		return Subnet{}, err
	}
	m.auditSubnet(ctx, "ipam.subnet.create", id, map[string]any{
		"cidr": f.CIDR, "name": f.Name, "relinked_addresses": relinked,
	})
	return getSubnet(ctx, m.pool, id)
}

// updateSubnet applies a partial update; the CIDR is immutable.
func (m *Module) updateSubnet(ctx context.Context, id string, in *subnetPatchRequest) (Subnet, error) {
	var (
		cidr    string
		changed []string
	)
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		cur, err := lockSubnet(ctx, tx, id, lockForWrite)
		if err != nil {
			return err
		}
		f, ch, err := applySubnetPatch(cur, in)
		if err != nil {
			return err
		}
		cidr, changed = cur.CIDR, ch
		if err := checkSubnetRefs(ctx, tx, f, changed); err != nil {
			return err
		}
		return mapWriteError(updateSubnet(ctx, tx, id, f))
	})
	if err != nil {
		return Subnet{}, err
	}
	m.auditSubnet(ctx, "ipam.subnet.update", id, map[string]any{"cidr": formatCIDRText(cidr), "fields": changed})
	return getSubnet(ctx, m.pool, id)
}

// deleteSubnet deletes a subnet. Its addresses still contained in another
// subnet are handed to the next most specific one first; the remaining ones
// are deleted by the cascade.
func (m *Module) deleteSubnet(ctx context.Context, id string) error {
	var (
		cur               subnetFields
		relinked, deleted int64
	)
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		if err := lockLinksExclusive(ctx, tx); err != nil {
			return err
		}
		var err error
		if cur, err = lockSubnet(ctx, tx, id, lockForDelete); err != nil {
			return err
		}
		if relinked, err = relinkOutOfSubnet(ctx, tx, id); err != nil {
			return err
		}
		deleted, err = deleteSubnet(ctx, tx, id)
		return err
	})
	if err != nil {
		return err
	}
	m.auditSubnet(ctx, "ipam.subnet.delete", id, map[string]any{
		"cidr": formatCIDRText(cur.CIDR), "name": cur.Name,
		"relinked_addresses": relinked, "deleted_addresses": deleted,
	})
	return nil
}

// formatCIDRText canonicalises a CIDR read from PostgreSQL.
func formatCIDRText(s string) string {
	if p, err := parsePrefix(s); err == nil {
		return p.String()
	}
	return s
}
