package inventory

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/internal/server/audit"
	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/events"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

func (m *Module) auditAsset(ctx context.Context, action, id string, meta map[string]any) {
	m.audit.Log(ctx, audit.Entry{Action: action, TargetType: "asset", TargetID: id, Metadata: meta})
}

// publishAll announces an inventory change for every key.
func (m *Module) publishAll(eventType string, keys []assetKey) {
	for _, k := range keys {
		m.bus.Publish(eventType, events.InventoryChangedData{AssetID: k.ID, Kind: k.Kind})
	}
}

// createAsset validates and stores a new manual asset.
func (m *Module) createAsset(ctx context.Context, in *createAssetRequest) (AssetDetail, error) {
	v := httpx.NewValidator()
	f := fieldsFromCreate(v, in)
	validateAssetFields(v, &f, allFields)
	if err := v.Err(); err != nil {
		return AssetDetail{}, err
	}
	var id string
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		err := placeAsset(ctx, tx, &f, placementRequest{
			ParentChanged:    true,
			LocationChanged:  true,
			ExplicitLocation: f.LocationID != nil,
		})
		if err != nil {
			return err
		}
		id, err = insertAsset(ctx, tx, &f)
		return err
	})
	if err != nil {
		return AssetDetail{}, err
	}
	m.auditAsset(ctx, "asset.create", id, map[string]any{"name": f.Name, "kind": f.Kind, "parent_id": f.ParentID})
	m.publishAll(events.AssetCreated, []assetKey{{ID: id, Kind: f.Kind}})
	return m.assetDetail(ctx, id)
}

// updateAsset applies a partial update. The asset row is locked for the
// whole transaction; a location change is propagated to every descendant in
// the same transaction.
func (m *Module) updateAsset(ctx context.Context, id string, in *updateAssetRequest) (AssetDetail, error) {
	var (
		patch   assetPatch
		touched []assetKey // assets whose API shape changed, besides id
		moved   int        // descendants whose location followed
		kind    string
	)
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		st, err := lockAssetTopDown(ctx, tx, id)
		if err != nil {
			return err
		}
		kind = st.Fields.Kind
		v := httpx.NewValidator()
		patch = applyAssetPatch(v, st.Fields, in)
		checkDiscoveryOwned(v, &st, patch.Changed)
		validateAssetFields(v, &patch.Next, patch.changed)
		if err := v.Err(); err != nil {
			return err
		}
		next := &patch.Next
		err = placeAsset(ctx, tx, next, placementRequest{
			SelfID:           id,
			ParentChanged:    patch.Changed["parent_id"],
			LocationChanged:  patch.Changed["location_id"],
			ExplicitLocation: in.LocationID.Set && in.LocationID.Value != nil,
		})
		if err != nil {
			return err
		}
		// A child's location follows its root: recompute the change flag
		// after placement settled it.
		if equalPtr(next.LocationID, st.Fields.LocationID) {
			delete(patch.Changed, "location_id")
		} else {
			patch.Changed["location_id"] = true
		}
		if len(patch.Changed) == 0 {
			return nil
		}
		if err := updateAssetRow(ctx, tx, id, next); err != nil {
			return err
		}
		if patch.Changed["location_id"] {
			keys, err := setSubtreeLocation(ctx, tx, id, next.LocationID)
			if err != nil {
				return err
			}
			moved = len(keys)
			touched = append(touched, keys...)
		}
		if patch.Changed["parent_id"] {
			// Both parents' children_count changed.
			if touched, err = appendParentKey(ctx, tx, touched, st.Fields.ParentID); err != nil {
				return err
			}
			touched, err = appendParentKey(ctx, tx, touched, next.ParentID)
		}
		return err
	})
	if err != nil {
		return AssetDetail{}, err
	}
	if len(patch.Changed) > 0 {
		meta := map[string]any{"fields": patch.changedList(), "changes": patch.diff()}
		if patch.Changed["parent_id"] {
			meta["parent_id"] = patch.Next.ParentID
		}
		if patch.Changed["location_id"] {
			meta["location_id"] = patch.Next.LocationID
			meta["descendants_moved"] = moved
		}
		m.auditAsset(ctx, "asset.update", id, meta)
		m.publishAll(events.AssetUpdated, append([]assetKey{{ID: id, Kind: kind}}, touched...))
	}
	return m.assetDetail(ctx, id)
}

// appendParentKey appends the key of parentID when set and still present
// (its children_count changed).
func appendParentKey(ctx context.Context, q db.Querier, keys []assetKey, parentID *string) ([]assetKey, error) {
	if parentID == nil {
		return keys, nil
	}
	var k assetKey
	err := q.QueryRow(ctx, `SELECT id, kind FROM assets WHERE id = $1`, *parentID).Scan(&k.ID, &k.Kind)
	if db.IsNoRows(err) {
		return keys, nil
	}
	if err != nil {
		return nil, err
	}
	return append(keys, k), nil
}

// deleteAsset deletes an asset and, through the foreign keys, its whole
// subtree. Live samples of every deleted asset are dropped and each deletion
// is announced.
func (m *Module) deleteAsset(ctx context.Context, id string) error {
	var (
		st      assetState
		subtree []assetKey
		parent  []assetKey
	)
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		var err error
		if st, err = lockAssetTopDown(ctx, tx, id); err != nil {
			return err
		}
		if subtree, err = subtreeKeys(ctx, tx, id); err != nil {
			return err
		}
		if parent, err = appendParentKey(ctx, tx, nil, st.Fields.ParentID); err != nil {
			return err
		}
		// A discovered container or guest deleted here must not be brought
		// back by the next inventory report; its external_ref is recorded
		// first (the delete cascades before deleteAssetRow returns).
		if st.ExternalRef != nil && *st.ExternalRef != "" && (st.Fields.Kind == "container" || st.Fields.Kind == "vm") {
			if err = recordDiscoveryTombstone(ctx, tx, *st.ExternalRef, st.Fields.Kind, st.Fields.Name); err != nil {
				return err
			}
		}
		return deleteAssetRow(ctx, tx, id)
	})
	if err != nil {
		return err
	}
	// Deepest first, the asset itself last, so clients never see an orphan.
	deleted := append(slices.Clone(subtree), assetKey{ID: id, Kind: st.Fields.Kind})
	slices.Reverse(deleted[:len(subtree)])
	for _, k := range deleted {
		m.live.Delete(k.ID)
	}
	m.auditAsset(ctx, "asset.delete", id, map[string]any{
		"name": st.Fields.Name, "kind": st.Fields.Kind, "source": st.Source, "deleted_descendants": len(subtree),
	})
	m.publishAll(events.AssetDeleted, deleted)
	m.publishAll(events.AssetUpdated, parent)
	return nil
}
