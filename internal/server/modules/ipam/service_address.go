package ipam

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/internal/server/audit"
	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// Lock order shared by every address write, so concurrent writers never
// deadlock: link advisory lock (shared) → subnet row (allocation) → asset key
// share → per-asset primary advisory lock → address rows.

func (m *Module) auditAddress(ctx context.Context, action, id string, meta map[string]any) {
	m.audit.Log(ctx, audit.Entry{Action: action, TargetType: "ip_address", TargetID: id, Metadata: meta})
}

// requireAsset checks (and key-share locks) an optional asset reference.
func requireAsset(ctx context.Context, q db.Querier, assetID *string) error {
	if assetID == nil {
		return nil
	}
	ok, err := lockAssetKey(ctx, q, *assetID)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.FieldError("asset_id", "does not exist")
	}
	return nil
}

// claimPrimary makes room for a new primary address of the asset in the
// family of f: it unsets the current one (except exceptID) under the
// per-asset lock and returns the ids it changed.
func claimPrimary(ctx context.Context, q db.Querier, f addressFields, exceptID string) ([]string, error) {
	if !f.IsPrimary || f.AssetID == nil {
		return []string{}, nil
	}
	if err := lockAssetPrimary(ctx, q, *f.AssetID); err != nil {
		return nil, err
	}
	return unsetPrimary(ctx, q, *f.AssetID, f.Version, exceptID)
}

// createAddress records an address manually.
func (m *Module) createAddress(ctx context.Context, in *addressCreateRequest) (IPAddress, error) {
	f, err := addressFieldsFromCreate(in)
	if err != nil {
		return IPAddress{}, err
	}
	var (
		id    string
		unset []string
	)
	err = db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		if err := lockLinksShared(ctx, tx); err != nil {
			return err
		}
		if err := requireAsset(ctx, tx, f.AssetID); err != nil {
			return err
		}
		subnetID, err := mostSpecificSubnet(ctx, tx, f.Address)
		if err != nil {
			return err
		}
		if err := m.checkOwnedRange(ctx, tx, subnetID, f.Address, in.OverrideOwned); err != nil {
			return err
		}
		if unset, err = claimPrimary(ctx, tx, f, ""); err != nil {
			return err
		}
		var inserted bool
		if id, inserted, err = insertAddress(ctx, tx, f, subnetID); err != nil {
			return mapWriteError(err)
		}
		if !inserted {
			return errDuplicateAddress()
		}
		return nil
	})
	if err != nil {
		return IPAddress{}, err
	}
	m.auditAddress(ctx, "ipam.address.create", id, addressAuditMeta(f, nil, unset, in.OverrideOwned))
	return getAddress(ctx, m.pool, id)
}

// peekAddress reads the owner and primary flag of an address without locking
// it, to take the per-asset primary lock before the row lock (lock order).
func peekAddress(ctx context.Context, q db.Querier, id string) (assetID *string, isPrimary bool, err error) {
	err = q.QueryRow(ctx, `SELECT asset_id, is_primary FROM ip_addresses WHERE id = $1`, id).Scan(&assetID, &isPrimary)
	if db.IsNoRows(err) {
		return nil, false, errAddressNotFound()
	}
	return assetID, isPrimary, err
}

// primaryTarget predicts the asset whose primary address may change when in
// is applied to a row owned by assetID (nil when none); newAsset is the
// normalised asset_id of the patch.
func primaryTarget(assetID *string, isPrimary bool, in *addressPatchRequest, newAsset *string) *string {
	target := assetID
	if in.AssetID.Set {
		target = newAsset
	}
	primary := isPrimary
	if in.IsPrimary != nil {
		primary = *in.IsPrimary
	}
	if !primary {
		return nil
	}
	return target
}

func sameID(a, b *string) bool { return (a == nil && b == nil) || (a != nil && b != nil && *a == *b) }

// updateAddress applies a partial update (see applyAddressPatch for the
// rules on discovered rows). The subnet link is re-detected.
func (m *Module) updateAddress(ctx context.Context, id string, in *addressPatchRequest) (IPAddress, error) {
	var (
		f        addressFields
		changed  []string
		unset    []string
		override = in.OverrideOwned != nil && *in.OverrideOwned
	)
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		if err := lockLinksShared(ctx, tx); err != nil {
			return err
		}
		newAsset := validUUIDOrNil(in.AssetID.Value)
		if in.AssetID.Set {
			if err := requireAsset(ctx, tx, newAsset); err != nil {
				return err
			}
		}
		peekAsset, peekPrimary, err := peekAddress(ctx, tx, id)
		if err != nil {
			return err
		}
		target := primaryTarget(peekAsset, peekPrimary, in, newAsset)
		if target != nil {
			if err := lockAssetPrimary(ctx, tx, *target); err != nil {
				return err
			}
		}
		cur, err := lockAddress(ctx, tx, id)
		if err != nil {
			return err
		}
		// The row may have changed between the peek and the lock; only a
		// different primary target matters (its lock is not held).
		if t := primaryTarget(cur.AssetID, cur.IsPrimary, in, newAsset); t != nil && !sameID(t, target) {
			return httpx.Conflict("The address was modified concurrently; retry")
		}
		if f, changed, err = applyAddressPatch(cur, in); err != nil {
			return err
		}
		subnetID, err := mostSpecificSubnet(ctx, tx, f.Address)
		if err != nil {
			return err
		}
		// The guard only gates a change of address: a row that already lives
		// outside the owned ranges (discovery, or an override at creation)
		// stays editable in place. override_owned accepts a move there.
		if in.Address != nil {
			if err := m.checkOwnedRange(ctx, tx, subnetID, f.Address, override); err != nil {
				return err
			}
		}
		if f.IsPrimary && f.AssetID != nil {
			// The prediction above locked this asset; unset its other primary.
			if unset, err = unsetPrimary(ctx, tx, *f.AssetID, f.Version, id); err != nil {
				return err
			}
		}
		return mapWriteError(updateAddress(ctx, tx, id, f, subnetID))
	})
	if err != nil {
		return IPAddress{}, err
	}
	m.auditAddress(ctx, "ipam.address.update", id, addressAuditMeta(f, changed, unset, override))
	return getAddress(ctx, m.pool, id)
}

// checkOwnedRange rejects (422) a manual address that belongs to a subnet
// owning ranges but falls outside all of them: such slots are "not ours",
// only discovery may record rows there (reality over configuration). The
// caller may override the check with an explicit, confirmed flag.
func (m *Module) checkOwnedRange(ctx context.Context, q db.Querier, subnetID *string, address string, override bool) error {
	if override || subnetID == nil {
		return nil
	}
	owned, err := m.ownedRanges(ctx, q, *subnetID)
	if err != nil || len(owned) == 0 {
		return err
	}
	a, err := parseAddr(address)
	if err != nil {
		return nil
	}
	if !inRanges(owned, a) {
		return httpx.FieldError("address",
			"This address is outside the owned ranges of its subnet and cannot be recorded manually")
	}
	return nil
}

// validUUIDOrNil drops values the validator will reject anyway, so the
// existence check does not turn a syntax error into a database error.
func validUUIDOrNil(s *string) *string {
	v := httpx.NewValidator()
	id := validateOptionalUUID(v, "asset_id", s)
	if !v.Valid() {
		return nil
	}
	return id
}

// deleteAddress releases an address (discovered rows included: discovery may
// record them again on the next report).
func (m *Module) deleteAddress(ctx context.Context, id string) error {
	address, source, err := deleteAddress(ctx, m.pool, id)
	if err != nil {
		return err
	}
	m.auditAddress(ctx, "ipam.address.delete", id, map[string]any{"address": address, "source": source})
	return nil
}

// addressAuditMeta describes an address write for the audit log.
func addressAuditMeta(f addressFields, changed, unset []string, overrideOwned bool) map[string]any {
	meta := map[string]any{"address": f.Address, "status": f.Status}
	if f.AssetID != nil {
		meta["asset_id"] = *f.AssetID
	}
	if changed != nil {
		meta["fields"] = changed
	}
	if len(unset) > 0 {
		meta["unset_primary_ids"] = unset
	}
	if overrideOwned {
		meta["override_owned"] = true
	}
	return meta
}
