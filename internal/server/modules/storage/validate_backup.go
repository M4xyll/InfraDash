package storage

import (
	"net/url"
	"strings"
	"time"

	"github.com/infradash/infradash/internal/server/httpx"
)

const (
	maxReportMessage = 2000
	// maxReportClockSkew tolerates backup hosts whose clock runs ahead.
	maxReportClockSkew = 5 * time.Minute
)

// validateTarget normalises and validates the full state of a backup target.
// capacityProvided tells whether the request carried total/used, which an
// agent-measured target does not accept.
func validateTarget(f *targetFields, capacityProvided bool) error {
	v := httpx.NewValidator()
	f.Name = strings.TrimSpace(f.Name)
	checkName(v, "name", f.Name)
	v.OneOf("type", f.Type, targetTypes...)
	f.AssetID = normUUID(v, "asset_id", f.AssetID)
	f.LocationID = normUUID(v, "location_id", f.LocationID)
	f.Provider = strings.TrimSpace(f.Provider)
	checkText(v, "provider", f.Provider, maxShortText)
	f.Endpoint = strings.TrimSpace(f.Endpoint)
	checkText(v, "endpoint", f.Endpoint, maxPathLength)
	v.Check(!endpointHasPassword(f.Endpoint), "endpoint", "must not contain credentials")
	if f.CapacitySource == "" {
		v.Add("capacity_source", "is required")
	} else {
		v.OneOf("capacity_source", f.CapacitySource, capacitySources...)
	}
	f.Mountpoint = strings.TrimSpace(f.Mountpoint)
	checkText(v, "mountpoint", f.Mountpoint, maxPathLength)
	v.Check(f.Mountpoint == "" || strings.HasPrefix(f.Mountpoint, "/"), "mountpoint", "must be an absolute path")
	checkBytes(v, "total_bytes", f.TotalBytes)
	checkBytes(v, "used_bytes", f.UsedBytes)
	v.IntBetween("warn_threshold_pct", f.WarnThresholdPct, 1, 100)
	checkNotes(v, "notes", f.Notes)

	if f.CapacitySource == capacityAgent {
		// The agent reads the filesystem mounted at mountpoint on asset_id.
		v.Check(f.AssetID != nil, "asset_id", "is required when capacity_source is agent")
		v.Check(f.Mountpoint != "", "mountpoint", "is required when capacity_source is agent")
		if capacityProvided {
			v.Add("total_bytes", "is measured by the agent when capacity_source is agent")
			v.Add("used_bytes", "is measured by the agent when capacity_source is agent")
		}
	} else if f.TotalBytes >= 0 && f.UsedBytes > f.TotalBytes {
		v.Add("used_bytes", "must not exceed total_bytes")
	}
	return v.Err()
}

// endpointHasPassword reports whether an endpoint URL embeds a password
// (endpoints are informational and displayed to every reader).
func endpointHasPassword(endpoint string) bool {
	if !strings.Contains(endpoint, "://") {
		return false
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.User == nil {
		return false
	}
	_, has := u.User.Password()
	return has
}

// validateJob normalises and validates a backup job.
func validateJob(f *jobFields) error {
	v := httpx.NewValidator()
	f.TargetID = normRequiredUUID(v, "target_id", f.TargetID)
	f.AssetID = normUUID(v, "asset_id", f.AssetID)
	f.Name = strings.TrimSpace(f.Name)
	checkName(v, "name", f.Name)
	f.Schedule = strings.TrimSpace(f.Schedule)
	checkText(v, "schedule", f.Schedule, maxShortText)
	f.Retention = strings.TrimSpace(f.Retention)
	checkText(v, "retention", f.Retention, maxShortText)
	checkNotes(v, "notes", f.Notes)
	return v.Err()
}

// validateReport validates a job report; finished_at defaults to now.
func validateReport(in *reportJobRequest, now time.Time) (jobReport, error) {
	v := httpx.NewValidator()
	r := jobReport{Status: in.Status, SizeBytes: in.SizeBytes, FinishedAt: now.UTC()}
	if in.Status == "" {
		v.Add("status", "is required")
	} else {
		v.OneOf("status", in.Status, backupStatuses...)
	}
	if in.SizeBytes != nil {
		checkBytes(v, "size_bytes", *in.SizeBytes)
	}
	if in.FinishedAt != nil {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(*in.FinishedAt))
		switch {
		case err != nil:
			v.Add("finished_at", "must be an RFC 3339 timestamp")
		case t.After(now.Add(maxReportClockSkew)):
			v.Add("finished_at", "must not be in the future")
		default:
			r.FinishedAt = t.UTC()
		}
	}
	if in.Message != nil {
		r.Message = strings.TrimSpace(*in.Message)
		v.MaxLen("message", r.Message, maxReportMessage)
		v.NoControlChars("message", r.Message, true)
	}
	return r, v.Err()
}
