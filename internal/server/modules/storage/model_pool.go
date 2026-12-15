package storage

import (
	"time"

	"github.com/infradash/infradash/internal/server/apitypes"
)

// Sources of pools and allocations (assets.source semantics).
const (
	sourceManual = "manual"
)

// poolTypes is the PoolType enum (docs/api.md §5, storage_pools.type CHECK).
var poolTypes = []string{
	"local", "dir", "lvm", "lvm-thin", "zfs", "ceph", "nfs", "cifs",
	"iscsi", "btrfs", "san", "nas", "pbs", "other",
}

// sources is the Source enum, used by list filters.
var sources = []string{"manual", "agent", "proxmox"}

// Pool is the StoragePool API shape.
type Pool struct {
	ID              string             `json:"id"`
	Asset           *apitypes.AssetRef `json:"asset"`
	Location        *apitypes.NamedRef `json:"location"`
	Name            string             `json:"name"`
	Type            string             `json:"type"`
	TotalBytes      int64              `json:"total_bytes"`
	UsedBytes       int64              `json:"used_bytes"`
	FreeBytes       int64              `json:"free_bytes"`
	AllocatedBytes  int64              `json:"allocated_bytes"`
	UsagePct        float64            `json:"usage_pct"`
	OvercommitPct   float64            `json:"overcommit_pct"`
	Shared          bool               `json:"shared"`
	Content         []string           `json:"content"`
	Enabled         bool               `json:"enabled"`
	Source          string             `json:"source"`
	ExternalRef     *string            `json:"external_ref"`
	Notes           string             `json:"notes"`
	AllocationCount int                `json:"allocation_count"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
}

// fillComputed derives the capacity fields from the stored ones.
func (p *Pool) fillComputed() {
	c := computeCapacity(p.TotalBytes, p.UsedBytes)
	p.FreeBytes = c.Free
	p.UsagePct = c.UsagePct
	p.OvercommitPct = percentOf(p.AllocatedBytes, p.TotalBytes)
}

// poolFields is the editable state of a pool, validated as a whole after
// defaults (create) or the patch (update) are applied.
type poolFields struct {
	Name       string
	Type       string
	AssetID    *string
	LocationID *string
	TotalBytes int64
	UsedBytes  int64
	Shared     bool
	Content    []string
	Enabled    bool
	Notes      string
}

// createPoolRequest is the body of POST /storage/pools.
type createPoolRequest struct {
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	AssetID    *string  `json:"asset_id"`
	LocationID *string  `json:"location_id"`
	TotalBytes *int64   `json:"total_bytes"`
	UsedBytes  *int64   `json:"used_bytes"`
	Shared     *bool    `json:"shared"`
	Content    []string `json:"content"`
	Enabled    *bool    `json:"enabled"`
	Notes      *string  `json:"notes"`
}

// fields applies the documented defaults.
func (in *createPoolRequest) fields() poolFields {
	f := poolFields{
		Name: in.Name, Type: in.Type, AssetID: in.AssetID, LocationID: in.LocationID,
		Content: in.Content, Enabled: true,
	}
	if in.TotalBytes != nil {
		f.TotalBytes = *in.TotalBytes
	}
	if in.UsedBytes != nil {
		f.UsedBytes = *in.UsedBytes
	}
	if in.Shared != nil {
		f.Shared = *in.Shared
	}
	if in.Enabled != nil {
		f.Enabled = *in.Enabled
	}
	if in.Notes != nil {
		f.Notes = *in.Notes
	}
	return f
}

// updatePoolRequest is the body of PATCH /storage/pools/{id} (absent =
// unchanged; asset_id/location_id accept null to clear).
type updatePoolRequest struct {
	Name       *string          `json:"name"`
	Type       *string          `json:"type"`
	AssetID    nullable[string] `json:"asset_id"`
	LocationID nullable[string] `json:"location_id"`
	TotalBytes *int64           `json:"total_bytes"`
	UsedBytes  *int64           `json:"used_bytes"`
	Shared     *bool            `json:"shared"`
	Content    *[]string        `json:"content"`
	Enabled    *bool            `json:"enabled"`
	Notes      *string          `json:"notes"`
}

// apply returns cur patched with the request.
func (in *updatePoolRequest) apply(cur poolFields) poolFields {
	f := cur
	if in.Name != nil {
		f.Name = *in.Name
	}
	if in.Type != nil {
		f.Type = *in.Type
	}
	f.AssetID = in.AssetID.apply(cur.AssetID)
	f.LocationID = in.LocationID.apply(cur.LocationID)
	if in.TotalBytes != nil {
		f.TotalBytes = *in.TotalBytes
	}
	if in.UsedBytes != nil {
		f.UsedBytes = *in.UsedBytes
	}
	if in.Shared != nil {
		f.Shared = *in.Shared
	}
	if in.Content != nil {
		f.Content = *in.Content
	}
	if in.Enabled != nil {
		f.Enabled = *in.Enabled
	}
	if in.Notes != nil {
		f.Notes = *in.Notes
	}
	return f
}

// changedFields lists the fields present in the request (audit metadata).
func (in *updatePoolRequest) changedFields() []string {
	out := in.lockedFields()
	if in.LocationID.Set {
		out = append(out, "location_id")
	}
	if in.Notes != nil {
		out = append(out, "notes")
	}
	return out
}

// lockedFields lists the present fields a discovered pool does not accept:
// discovery owns everything but location_id and notes.
func (in *updatePoolRequest) lockedFields() []string {
	out := []string{}
	add := func(present bool, name string) {
		if present {
			out = append(out, name)
		}
	}
	add(in.Name != nil, "name")
	add(in.Type != nil, "type")
	add(in.AssetID.Set, "asset_id")
	add(in.TotalBytes != nil, "total_bytes")
	add(in.UsedBytes != nil, "used_bytes")
	add(in.Shared != nil, "shared")
	add(in.Content != nil, "content")
	add(in.Enabled != nil, "enabled")
	return out
}
