package storage_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/internal/server/modules/storage"
)

var targetKeys = []string{"id", "name", "type", "asset", "location", "provider", "endpoint", "capacity_source",
	"mountpoint", "total_bytes", "used_bytes", "free_bytes", "usage_pct", "warn_threshold_pct", "jobs_count",
	"failed_jobs", "capacity_updated_at", "notes", "created_at", "updated_at"}

var jobKeys = []string{"id", "target", "asset", "name", "schedule", "retention", "enabled", "last_run_at",
	"last_status", "last_size_bytes", "last_message", "notes", "created_at", "updated_at"}

func TestBackupTargets(t *testing.T) {
	h := newHarness(t)
	a := h.admin
	fra := h.insertLocation("Frankfurt")
	nas := h.insertServer("nas1", &fra)

	// Manual target: capacity entered by hand and stamped.
	res := a.Do(http.MethodPost, "/api/v1/backups/targets", map[string]any{
		"name": "Hetzner Box", "type": "storage_box", "provider": "Hetzner", "endpoint": "u123.your-storagebox.de",
		"capacity_source": "manual", "total_bytes": 1000 * gib, "used_bytes": 900 * gib, "warn_threshold_pct": 80,
	}).Expect(t, 201)
	assertExactKeys(t, "BackupTarget", res.Body, targetKeys...)
	if rawField(t, res.Body, "asset") != "null" || rawField(t, res.Body, "location") != "null" {
		t.Fatalf("null refs %s", res.Body)
	}
	var box storage.Target
	res.JSON(t, &box)
	if box.FreeBytes != 100*gib || box.UsagePct != 90 || box.WarnThresholdPct != 80 || box.CapacityUpdatedAt == nil ||
		box.JobsCount != 0 || box.FailedJobs != 0 || box.CapacitySource != "manual" {
		t.Fatalf("box %+v", box)
	}

	// Duplicate names (case-insensitive) conflict.
	a.Do(http.MethodPost, "/api/v1/backups/targets", map[string]any{"name": "hetzner box", "type": "s3",
		"capacity_source": "manual"}).Expect(t, 409)

	// Agent-measured targets need an asset and a mountpoint, and refuse figures.
	res = a.Do(http.MethodPost, "/api/v1/backups/targets", map[string]any{"name": "nas", "type": "nfs",
		"capacity_source": "agent"}).Expect(t, 422)
	if d := errorDetails(t, res); d["asset_id"] == "" || d["mountpoint"] == "" {
		t.Fatalf("agent details %v", d)
	}
	a.Do(http.MethodPost, "/api/v1/backups/targets", map[string]any{"name": "nas", "type": "nfs", "capacity_source": "agent",
		"asset_id": nas, "mountpoint": "/srv/backup", "total_bytes": 5}).Expect(t, 422)
	a.Do(http.MethodPost, "/api/v1/backups/targets", map[string]any{"name": "nas", "type": "nfs", "capacity_source": "manual",
		"warn_threshold_pct": 0}).Expect(t, 422)
	a.Do(http.MethodPost, "/api/v1/backups/targets", map[string]any{"name": "nas", "type": "nfs"}).Expect(t, 422)

	var agent storage.Target
	res = a.Do(http.MethodPost, "/api/v1/backups/targets", map[string]any{"name": "nas", "type": "nfs",
		"capacity_source": "agent", "asset_id": nas, "mountpoint": "/srv/backup"}).Expect(t, 201)
	if rawField(t, res.Body, "capacity_updated_at") != "null" {
		t.Fatalf("agent target before any report %s", res.Body)
	}
	res.JSON(t, &agent)
	if agent.Asset == nil || agent.Asset.ID != nas || agent.Location == nil || agent.Location.ID != fra ||
		agent.WarnThresholdPct != 85 || agent.TotalBytes != 0 {
		t.Fatalf("agent target %+v", agent)
	}

	// The agent measurement (written by ingestion) survives unrelated edits
	// but total/used stay read-only.
	h.exec(`UPDATE backup_targets SET total_bytes = 100, used_bytes = 40, capacity_updated_at = now() WHERE id = $1`, agent.ID)
	a.Do(http.MethodPatch, "/api/v1/backups/targets/"+agent.ID, map[string]any{"used_bytes": 1}).Expect(t, 422)
	a.Do(http.MethodPatch, "/api/v1/backups/targets/"+agent.ID, map[string]any{"notes": "rack 3"}).Expect(t, 200).JSON(t, &agent)
	if agent.TotalBytes != 100 || agent.UsedBytes != 40 || agent.UsagePct != 40 || agent.CapacityUpdatedAt == nil || agent.Notes != "rack 3" {
		t.Fatalf("agent edit %+v", agent)
	}
	// Another mountpoint: the old figures no longer apply.
	a.Do(http.MethodPatch, "/api/v1/backups/targets/"+agent.ID, map[string]any{"mountpoint": "/mnt/other"}).Expect(t, 200).JSON(t, &agent)
	if agent.TotalBytes != 0 || agent.CapacityUpdatedAt != nil {
		t.Fatalf("stale agent figures %+v", agent)
	}
	// Removing the asset of an agent target is refused.
	a.Do(http.MethodPatch, "/api/v1/backups/targets/"+agent.ID, map[string]any{"asset_id": nil}).Expect(t, 422)
	// Switching to manual makes the figures editable.
	a.Do(http.MethodPatch, "/api/v1/backups/targets/"+agent.ID, map[string]any{"capacity_source": "manual",
		"total_bytes": 50, "used_bytes": 10, "asset_id": nil}).Expect(t, 200).JSON(t, &agent)
	if agent.TotalBytes != 50 || agent.UsagePct != 20 || agent.Asset != nil || agent.CapacityUpdatedAt == nil {
		t.Fatalf("manual switch %+v", agent)
	}
	a.Do(http.MethodPatch, "/api/v1/backups/targets/"+agent.ID, map[string]any{"name": "HETZNER BOX"}).Expect(t, 409)

	// List and filters.
	var list struct {
		Items []storage.Target `json:"items"`
		Total int              `json:"total"`
	}
	for q, want := range map[string]int{"": 2, "?type=nfs": 1, "?q=hetzner": 1, "?q=storagebox": 1, "?sort=-usage_pct": 2} {
		a.Do(http.MethodGet, "/api/v1/backups/targets"+q, nil).Expect(t, 200).JSON(t, &list)
		if list.Total != want {
			t.Errorf("%q: total %d, want %d", q, list.Total, want)
		}
	}
	a.Do(http.MethodGet, "/api/v1/backups/targets?type=tape", nil).Expect(t, 422)

	a.Do(http.MethodGet, "/api/v1/backups/targets/"+box.ID, nil).Expect(t, 200)
	a.Do(http.MethodDelete, "/api/v1/backups/targets/"+agent.ID, nil).Expect(t, 204)
	a.Do(http.MethodGet, "/api/v1/backups/targets/"+agent.ID, nil).Expect(t, 404)

	h.expectAudit(map[string]int{"backup.target.create": 2, "backup.target.update": 3, "backup.target.delete": 1})
}

func TestBackupJobsAndReports(t *testing.T) {
	h := newHarness(t)
	a := h.admin
	web := h.insertServer("web1", nil)

	var target storage.Target
	a.Do(http.MethodPost, "/api/v1/backups/targets", map[string]any{"name": "pbs", "type": "pbs",
		"capacity_source": "manual"}).Expect(t, 201).JSON(t, &target)

	res := a.Do(http.MethodPost, "/api/v1/backups/jobs", map[string]any{"target_id": "6f1c2a0e-1111-4222-8333-444455556666", "name": "x"}).Expect(t, 422)
	if d := errorDetails(t, res); d["target_id"] != "does not exist" {
		t.Fatalf("details %v", d)
	}
	a.Do(http.MethodPost, "/api/v1/backups/jobs", map[string]any{"target_id": target.ID}).Expect(t, 422)

	res = a.Do(http.MethodPost, "/api/v1/backups/jobs", map[string]any{"target_id": target.ID, "asset_id": web,
		"name": "web nightly", "schedule": "0 3 * * *", "retention": "7d"}).Expect(t, 201)
	assertExactKeys(t, "BackupJob", res.Body, jobKeys...)
	for _, f := range []string{"last_run_at", "last_size_bytes"} {
		if rawField(t, res.Body, f) != "null" {
			t.Fatalf("%s must be null before any run: %s", f, res.Body)
		}
	}
	var job storage.Job
	res.JSON(t, &job)
	if job.LastStatus != "unknown" || !job.Enabled || job.Target.Name != "pbs" || job.Asset == nil || job.Asset.Name != "web1" {
		t.Fatalf("job %+v", job)
	}
	var other storage.Job
	a.Do(http.MethodPost, "/api/v1/backups/jobs", map[string]any{"target_id": target.ID, "name": "db", "enabled": false}).
		Expect(t, 201).JSON(t, &other)

	a.Do(http.MethodPatch, "/api/v1/backups/jobs/"+other.ID, map[string]any{"retention": "30d", "asset_id": web}).
		Expect(t, 200).JSON(t, &other)
	if other.Retention != "30d" || other.Asset == nil || other.Enabled {
		t.Fatalf("patched job %+v", other)
	}
	a.Do(http.MethodPatch, "/api/v1/backups/jobs/"+other.ID, map[string]any{"name": ""}).Expect(t, 422)

	// Reports: a backup script with a scoped API token.
	sub := h.deps.Bus.Subscribe("test", 16, events.BackupFailed)
	defer sub.Close()
	script := h.tokenClient("storage:write")
	finished := time.Now().Add(-time.Minute).UTC().Truncate(time.Second)
	script.Do(http.MethodPost, "/api/v1/backups/jobs/"+job.ID+"/report", map[string]any{
		"status": "success", "size_bytes": 12 * gib, "finished_at": finished.Format(time.RFC3339)}).
		Expect(t, 200).JSON(t, &job)
	if job.LastStatus != "success" || job.LastSizeBytes == nil || *job.LastSizeBytes != 12*gib ||
		job.LastRunAt == nil || !job.LastRunAt.Equal(finished) {
		t.Fatalf("after success %+v", job)
	}
	expectNoEvent(t, sub)

	script.Do(http.MethodPost, "/api/v1/backups/jobs/"+job.ID+"/report", map[string]any{"status": "exploded"}).Expect(t, 422)
	script.Do(http.MethodPost, "/api/v1/backups/jobs/"+job.ID+"/report", map[string]any{"status": "success", "size_bytes": -1}).Expect(t, 422)
	script.Do(http.MethodPost, "/api/v1/backups/jobs/"+job.ID+"/report", map[string]any{"status": "success", "finished_at": "soon"}).Expect(t, 422)
	script.Do(http.MethodPost, "/api/v1/backups/jobs/6f1c2a0e-1111-4222-8333-444455556666/report", map[string]any{"status": "success"}).Expect(t, 404)

	before := time.Now().UTC().Add(-time.Second)
	script.Do(http.MethodPost, "/api/v1/backups/jobs/"+job.ID+"/report", map[string]any{
		"status": "failed", "message": "datastore full"}).Expect(t, 200).JSON(t, &job)
	if job.LastStatus != "failed" || job.LastMessage != "datastore full" || job.LastSizeBytes != nil ||
		job.LastRunAt == nil || job.LastRunAt.Before(before) {
		t.Fatalf("after failure %+v", job)
	}
	ev := receive(t, sub)
	data, ok := ev.Data.(events.BackupFailedData)
	if ev.Type != events.BackupFailed || !ok || data.JobID != job.ID || data.Name != "web nightly" ||
		data.TargetName != "pbs" || data.AssetName != "web1" || data.Message != "datastore full" {
		t.Fatalf("event %+v", ev)
	}

	// Target counters.
	a.Do(http.MethodGet, "/api/v1/backups/targets/"+target.ID, nil).Expect(t, 200).JSON(t, &target)
	if target.JobsCount != 2 || target.FailedJobs != 1 {
		t.Fatalf("target counters %+v", target)
	}

	// Listing and filters.
	var list struct {
		Items []storage.Job `json:"items"`
		Total int           `json:"total"`
	}
	for q, want := range map[string]int{"": 2, "?status=failed": 1, "?status=unknown": 1, "?asset_id=" + web: 2,
		"?target_id=" + target.ID: 2} {
		a.Do(http.MethodGet, "/api/v1/backups/jobs"+q, nil).Expect(t, 200).JSON(t, &list)
		if list.Total != want {
			t.Errorf("%q: total %d, want %d", q, list.Total, want)
		}
	}
	a.Do(http.MethodGet, "/api/v1/backups/jobs?status=bad", nil).Expect(t, 422)

	// A read-only token cannot report.
	h.tokenClient("storage:read").Do(http.MethodPost, "/api/v1/backups/jobs/"+job.ID+"/report",
		map[string]any{"status": "success"}).Expect(t, 403)

	a.Do(http.MethodDelete, "/api/v1/backups/jobs/"+other.ID, nil).Expect(t, 204)
	a.Do(http.MethodDelete, "/api/v1/backups/jobs/"+other.ID, nil).Expect(t, 404)
	// Deleting the target cascades to its jobs.
	a.Do(http.MethodDelete, "/api/v1/backups/targets/"+target.ID, nil).Expect(t, 204)
	a.Do(http.MethodGet, "/api/v1/backups/jobs/"+job.ID, nil).Expect(t, 404)

	h.expectAudit(map[string]int{"backup.job.create": 2, "backup.job.update": 1, "backup.job.delete": 1,
		"backup.job.report": 2})
}
