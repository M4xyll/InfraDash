package storage

import (
	"time"

	"github.com/infradash/infradash/internal/server/apitypes"
)

// Allocation is the StorageAllocation API shape.
type Allocation struct {
	ID        string             `json:"id"`
	Pool      apitypes.NamedRef  `json:"pool"`
	Asset     *apitypes.AssetRef `json:"asset"`
	Name      string             `json:"name"`
	SizeBytes int64              `json:"size_bytes"`
	Source    string             `json:"source"`
	Notes     string             `json:"notes"`
	CreatedAt time.Time          `json:"created_at"`
	UpdatedAt time.Time          `json:"updated_at"`
}

// allocationFields is the editable state of an allocation.
type allocationFields struct {
	PoolID    string
	AssetID   *string
	Name      string
	SizeBytes int64
	Notes     string
}

// createAllocationRequest is the body of POST /storage/allocations.
type createAllocationRequest struct {
	PoolID    string  `json:"pool_id"`
	AssetID   *string `json:"asset_id"`
	Name      *string `json:"name"`
	SizeBytes *int64  `json:"size_bytes"`
	Notes     *string `json:"notes"`
}

func (in *createAllocationRequest) fields() allocationFields {
	f := allocationFields{PoolID: in.PoolID, AssetID: in.AssetID}
	if in.Name != nil {
		f.Name = *in.Name
	}
	if in.SizeBytes != nil {
		f.SizeBytes = *in.SizeBytes
	}
	if in.Notes != nil {
		f.Notes = *in.Notes
	}
	return f
}

// updateAllocationRequest is the body of PATCH /storage/allocations/{id}.
type updateAllocationRequest struct {
	PoolID    *string          `json:"pool_id"`
	AssetID   nullable[string] `json:"asset_id"`
	Name      *string          `json:"name"`
	SizeBytes *int64           `json:"size_bytes"`
	Notes     *string          `json:"notes"`
}

func (in *updateAllocationRequest) apply(cur allocationFields) allocationFields {
	f := cur
	if in.PoolID != nil {
		f.PoolID = *in.PoolID
	}
	f.AssetID = in.AssetID.apply(cur.AssetID)
	if in.Name != nil {
		f.Name = *in.Name
	}
	if in.SizeBytes != nil {
		f.SizeBytes = *in.SizeBytes
	}
	if in.Notes != nil {
		f.Notes = *in.Notes
	}
	return f
}

func (in *updateAllocationRequest) changedFields() []string {
	out := []string{}
	add := func(present bool, name string) {
		if present {
			out = append(out, name)
		}
	}
	add(in.PoolID != nil, "pool_id")
	add(in.AssetID.Set, "asset_id")
	add(in.Name != nil, "name")
	add(in.SizeBytes != nil, "size_bytes")
	add(in.Notes != nil, "notes")
	return out
}
