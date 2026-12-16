package inventory

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// placementRequest describes what a create/update asks of the hierarchy.
type placementRequest struct {
	SelfID           string // "" on create
	ParentChanged    bool   // validate kind/parent rules and cycles
	LocationChanged  bool   // a server's location must exist
	ExplicitLocation bool   // the request carried a non-null location_id
}

// placeAsset validates the parent of f and settles its location: a server
// (or a standalone VM without parent) keeps the requested location (which
// must exist); a child with a parent always takes its root server's
// location, so asking for another one is an error.
// It must run inside the write transaction (it locks the parent chain).
func placeAsset(ctx context.Context, tx pgx.Tx, f *assetFields, req placementRequest) error {
	v := httpx.NewValidator()
	if f.Kind == kindServer || f.ParentID == nil {
		if req.ParentChanged || req.SelfID == "" {
			checkPlacement(v, f.Kind, f.ParentID != nil, "")
		}
		if err := v.Err(); err != nil {
			return err
		}
		// Containers always have a parent (checkPlacement above fails
		// otherwise), so this is a server or a standalone VM: its location
		// is its own and must exist.
		if req.LocationChanged && f.LocationID != nil {
			ok, err := locationExists(ctx, tx, *f.LocationID)
			if err != nil {
				return err
			}
			if !ok {
				return httpx.FieldError("location_id", "does not exist")
			}
		}
		return nil
	}

	if req.ParentChanged && req.SelfID != "" && *f.ParentID == req.SelfID {
		return httpx.FieldError("parent_id", "must not be the asset itself")
	}
	p, err := placementOf(ctx, tx, *f.ParentID)
	if err != nil {
		return err
	}
	if req.ParentChanged {
		checkPlacement(v, f.Kind, true, p.ParentKind)
		if err := v.Err(); err != nil {
			return err
		}
		if req.SelfID != "" {
			cycle, err := isSelfOrAncestor(ctx, tx, req.SelfID, *f.ParentID)
			if err != nil {
				return err
			}
			if cycle {
				return httpx.FieldError("parent_id", "must not be one of the asset's descendants")
			}
		}
	}
	if req.ExplicitLocation && !equalPtr(f.LocationID, p.RootLocation) {
		return httpx.FieldError("location_id", "is inherited from the parent server and cannot be set on a "+f.Kind)
	}
	f.LocationID = p.RootLocation
	return nil
}
