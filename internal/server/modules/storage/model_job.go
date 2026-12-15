package storage

import (
	"time"

	"github.com/infradash/infradash/internal/server/apitypes"
)

// Backup statuses (backup_jobs.last_status CHECK).
const (
	statusFailed  = "failed"
	statusUnknown = "unknown"
)

// backupStatuses is the BackupStatus enum.
var backupStatuses = []string{"success", "warning", statusFailed, "running", statusUnknown}

// Job is the BackupJob API shape.
type Job struct {
	ID            string             `json:"id"`
	Target        apitypes.NamedRef  `json:"target"`
	Asset         *apitypes.AssetRef `json:"asset"`
	Name          string             `json:"name"`
	Schedule      string             `json:"schedule"`
	Retention     string             `json:"retention"`
	Enabled       bool               `json:"enabled"`
	LastRunAt     *time.Time         `json:"last_run_at"`
	LastStatus    string             `json:"last_status"`
	LastSizeBytes *int64             `json:"last_size_bytes"`
	LastMessage   string             `json:"last_message"`
	Notes         string             `json:"notes"`
	CreatedAt     time.Time          `json:"created_at"`
	UpdatedAt     time.Time          `json:"updated_at"`
}

// jobFields is the editable state of a backup job.
type jobFields struct {
	TargetID  string
	AssetID   *string
	Name      string
	Schedule  string
	Retention string
	Enabled   bool
	Notes     string
}

// createJobRequest is the body of POST /backups/jobs.
type createJobRequest struct {
	TargetID  string  `json:"target_id"`
	AssetID   *string `json:"asset_id"`
	Name      string  `json:"name"`
	Schedule  *string `json:"schedule"`
	Retention *string `json:"retention"`
	Enabled   *bool   `json:"enabled"`
	Notes     *string `json:"notes"`
}

func (in *createJobRequest) fields() jobFields {
	f := jobFields{TargetID: in.TargetID, AssetID: in.AssetID, Name: in.Name, Enabled: true}
	setString(&f.Schedule, in.Schedule)
	setString(&f.Retention, in.Retention)
	setString(&f.Notes, in.Notes)
	if in.Enabled != nil {
		f.Enabled = *in.Enabled
	}
	return f
}

// updateJobRequest is the body of PATCH /backups/jobs/{id}.
type updateJobRequest struct {
	TargetID  *string          `json:"target_id"`
	AssetID   nullable[string] `json:"asset_id"`
	Name      *string          `json:"name"`
	Schedule  *string          `json:"schedule"`
	Retention *string          `json:"retention"`
	Enabled   *bool            `json:"enabled"`
	Notes     *string          `json:"notes"`
}

func (in *updateJobRequest) apply(cur jobFields) jobFields {
	f := cur
	setString(&f.TargetID, in.TargetID)
	f.AssetID = in.AssetID.apply(cur.AssetID)
	setString(&f.Name, in.Name)
	setString(&f.Schedule, in.Schedule)
	setString(&f.Retention, in.Retention)
	if in.Enabled != nil {
		f.Enabled = *in.Enabled
	}
	setString(&f.Notes, in.Notes)
	return f
}

func (in *updateJobRequest) changedFields() []string {
	out := []string{}
	add := func(present bool, name string) {
		if present {
			out = append(out, name)
		}
	}
	add(in.TargetID != nil, "target_id")
	add(in.AssetID.Set, "asset_id")
	add(in.Name != nil, "name")
	add(in.Schedule != nil, "schedule")
	add(in.Retention != nil, "retention")
	add(in.Enabled != nil, "enabled")
	add(in.Notes != nil, "notes")
	return out
}

// reportJobRequest is the body of POST /backups/jobs/{id}/report. finished_at
// is decoded as a string so a malformed timestamp is a 422 on that field
// instead of a generic JSON error.
type reportJobRequest struct {
	Status     string  `json:"status"`
	SizeBytes  *int64  `json:"size_bytes"`
	FinishedAt *string `json:"finished_at"`
	Message    *string `json:"message"`
}

// jobReport is a validated report.
type jobReport struct {
	Status     string
	SizeBytes  *int64
	FinishedAt time.Time
	Message    string
}
