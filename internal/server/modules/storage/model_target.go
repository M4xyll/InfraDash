package storage

import (
	"time"

	"github.com/infradash/infradash/internal/server/apitypes"
)

// Capacity sources of backup targets.
const (
	capacityManual = "manual"
	capacityAgent  = "agent"
)

// targetTypes is the BackupTargetType enum (backup_targets.type CHECK).
var targetTypes = []string{"pbs", "storage_box", "s3", "nfs", "smb", "sftp", "server", "other"}

// capacitySources is the capacity_source enum.
var capacitySources = []string{capacityManual, capacityAgent}

// defaultWarnThresholdPct mirrors the column default.
const defaultWarnThresholdPct = 85

// Target is the BackupTarget API shape.
type Target struct {
	ID                string             `json:"id"`
	Name              string             `json:"name"`
	Type              string             `json:"type"`
	Asset             *apitypes.AssetRef `json:"asset"`
	Location          *apitypes.NamedRef `json:"location"`
	Provider          string             `json:"provider"`
	Endpoint          string             `json:"endpoint"`
	CapacitySource    string             `json:"capacity_source"`
	Mountpoint        string             `json:"mountpoint"`
	TotalBytes        int64              `json:"total_bytes"`
	UsedBytes         int64              `json:"used_bytes"`
	FreeBytes         int64              `json:"free_bytes"`
	UsagePct          float64            `json:"usage_pct"`
	WarnThresholdPct  int                `json:"warn_threshold_pct"`
	JobsCount         int                `json:"jobs_count"`
	FailedJobs        int                `json:"failed_jobs"`
	CapacityUpdatedAt *time.Time         `json:"capacity_updated_at"`
	Notes             string             `json:"notes"`
	CreatedAt         time.Time          `json:"created_at"`
	UpdatedAt         time.Time          `json:"updated_at"`
}

func (t *Target) fillComputed() {
	c := computeCapacity(t.TotalBytes, t.UsedBytes)
	t.FreeBytes = c.Free
	t.UsagePct = c.UsagePct
}

// targetFields is the editable state of a backup target.
type targetFields struct {
	Name              string
	Type              string
	AssetID           *string
	LocationID        *string
	Provider          string
	Endpoint          string
	CapacitySource    string
	Mountpoint        string
	TotalBytes        int64
	UsedBytes         int64
	WarnThresholdPct  int
	Notes             string
	CapacityUpdatedAt *time.Time // not editable: derived by resolveTargetCapacity
}

// createTargetRequest is the body of POST /backups/targets.
type createTargetRequest struct {
	Name             string  `json:"name"`
	Type             string  `json:"type"`
	AssetID          *string `json:"asset_id"`
	LocationID       *string `json:"location_id"`
	Provider         *string `json:"provider"`
	Endpoint         *string `json:"endpoint"`
	CapacitySource   string  `json:"capacity_source"`
	Mountpoint       *string `json:"mountpoint"`
	TotalBytes       *int64  `json:"total_bytes"`
	UsedBytes        *int64  `json:"used_bytes"`
	WarnThresholdPct *int    `json:"warn_threshold_pct"`
	Notes            *string `json:"notes"`
}

func (in *createTargetRequest) fields() targetFields {
	f := targetFields{
		Name: in.Name, Type: in.Type, AssetID: in.AssetID, LocationID: in.LocationID,
		CapacitySource: in.CapacitySource, WarnThresholdPct: defaultWarnThresholdPct,
	}
	setString(&f.Provider, in.Provider)
	setString(&f.Endpoint, in.Endpoint)
	setString(&f.Mountpoint, in.Mountpoint)
	setString(&f.Notes, in.Notes)
	if in.TotalBytes != nil {
		f.TotalBytes = *in.TotalBytes
	}
	if in.UsedBytes != nil {
		f.UsedBytes = *in.UsedBytes
	}
	if in.WarnThresholdPct != nil {
		f.WarnThresholdPct = *in.WarnThresholdPct
	}
	return f
}

// capacityProvided reports whether the caller set total/used explicitly.
func (in *createTargetRequest) capacityProvided() bool {
	return in.TotalBytes != nil || in.UsedBytes != nil
}

// updateTargetRequest is the body of PATCH /backups/targets/{id}.
type updateTargetRequest struct {
	Name             *string          `json:"name"`
	Type             *string          `json:"type"`
	AssetID          nullable[string] `json:"asset_id"`
	LocationID       nullable[string] `json:"location_id"`
	Provider         *string          `json:"provider"`
	Endpoint         *string          `json:"endpoint"`
	CapacitySource   *string          `json:"capacity_source"`
	Mountpoint       *string          `json:"mountpoint"`
	TotalBytes       *int64           `json:"total_bytes"`
	UsedBytes        *int64           `json:"used_bytes"`
	WarnThresholdPct *int             `json:"warn_threshold_pct"`
	Notes            *string          `json:"notes"`
}

func (in *updateTargetRequest) apply(cur targetFields) targetFields {
	f := cur
	setString(&f.Name, in.Name)
	setString(&f.Type, in.Type)
	f.AssetID = in.AssetID.apply(cur.AssetID)
	f.LocationID = in.LocationID.apply(cur.LocationID)
	setString(&f.Provider, in.Provider)
	setString(&f.Endpoint, in.Endpoint)
	setString(&f.CapacitySource, in.CapacitySource)
	setString(&f.Mountpoint, in.Mountpoint)
	if in.TotalBytes != nil {
		f.TotalBytes = *in.TotalBytes
	}
	if in.UsedBytes != nil {
		f.UsedBytes = *in.UsedBytes
	}
	if in.WarnThresholdPct != nil {
		f.WarnThresholdPct = *in.WarnThresholdPct
	}
	setString(&f.Notes, in.Notes)
	return f
}

func (in *updateTargetRequest) capacityProvided() bool {
	return in.TotalBytes != nil || in.UsedBytes != nil
}

func (in *updateTargetRequest) changedFields() []string {
	out := []string{}
	add := func(present bool, name string) {
		if present {
			out = append(out, name)
		}
	}
	add(in.Name != nil, "name")
	add(in.Type != nil, "type")
	add(in.AssetID.Set, "asset_id")
	add(in.LocationID.Set, "location_id")
	add(in.Provider != nil, "provider")
	add(in.Endpoint != nil, "endpoint")
	add(in.CapacitySource != nil, "capacity_source")
	add(in.Mountpoint != nil, "mountpoint")
	add(in.TotalBytes != nil, "total_bytes")
	add(in.UsedBytes != nil, "used_bytes")
	add(in.WarnThresholdPct != nil, "warn_threshold_pct")
	add(in.Notes != nil, "notes")
	return out
}

// setString copies *src into dst when src is not nil.
func setString(dst *string, src *string) {
	if src != nil {
		*dst = *src
	}
}

// resolveTargetCapacity decides the stored capacity of a target after an
// edit. Agent-measured capacity belongs to one filesystem of one asset: when
// a target becomes agent-measured, or its asset/mountpoint changes, the old
// figures no longer describe it and are reset until the next agent report
// (capacity_updated_at = null signals "waiting for the agent"). Manual
// figures entered by the user are stamped with the edit time.
func resolveTargetCapacity(cur, next *targetFields, capacityProvided bool, now time.Time) {
	if next.CapacitySource == capacityAgent {
		sameSource := cur != nil && cur.CapacitySource == capacityAgent &&
			equalPtr(cur.AssetID, next.AssetID) && cur.Mountpoint == next.Mountpoint
		if !sameSource {
			next.TotalBytes, next.UsedBytes, next.CapacityUpdatedAt = 0, 0, nil
		}
		return
	}
	if capacityProvided {
		t := now.UTC()
		next.CapacityUpdatedAt = &t
	}
}

func equalPtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
