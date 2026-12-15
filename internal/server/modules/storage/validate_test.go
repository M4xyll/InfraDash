package storage

import (
	"strings"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/httpx"
)

// fieldErrors returns the per-field details of a validation error.
func fieldErrors(t *testing.T, err error) map[string]string {
	t.Helper()
	if err == nil {
		return map[string]string{}
	}
	e, ok := httpx.AsError(err)
	if !ok || e.Status != 422 {
		t.Fatalf("expected a 422 *httpx.Error, got %v", err)
	}
	return e.Details
}

func ptr[T any](v T) *T { return &v }

func TestValidatePool(t *testing.T) {
	ok := poolFields{Name: "  tank ", Type: "zfs", TotalBytes: 100, UsedBytes: 100,
		AssetID: ptr("6F1C2A0E-1111-4222-8333-444455556666"), Content: []string{"Images", "images", "rootdir"}, Enabled: true}
	if err := validatePool(&ok, false); err != nil {
		t.Fatalf("valid pool rejected: %v", err)
	}
	if ok.Name != "tank" || *ok.AssetID != "6f1c2a0e-1111-4222-8333-444455556666" ||
		strings.Join(ok.Content, ",") != "images,rootdir" {
		t.Fatalf("not normalised: %+v", ok)
	}
	if ok.Content == nil {
		t.Fatal("content must never be nil")
	}

	bad := poolFields{Name: "", Type: "floppy", TotalBytes: 10, UsedBytes: 11, AssetID: ptr("nope"),
		Content: []string{"bad content!"}, Notes: strings.Repeat("x", maxNotesLength+1)}
	errs := fieldErrors(t, validatePool(&bad, true))
	for _, f := range []string{"name", "type", "used_bytes", "asset_id", "content", "notes", "total_bytes"} {
		if errs[f] == "" {
			t.Errorf("expected an error on %s, got %v", f, errs)
		}
	}
	if errs["total_bytes"] != "is required" {
		t.Errorf("missing total: %q", errs["total_bytes"])
	}

	neg := poolFields{Name: "n", Type: "dir", TotalBytes: -1, UsedBytes: -1}
	errs = fieldErrors(t, validatePool(&neg, false))
	if errs["total_bytes"] == "" || errs["used_bytes"] == "" {
		t.Fatalf("negative sizes accepted: %v", errs)
	}

	many := poolFields{Name: "n", Type: "dir", Content: make([]string, maxContentItems+1)}
	if fieldErrors(t, validatePool(&many, false))["content"] == "" {
		t.Fatal("too many content entries accepted")
	}
}

func TestDiscoveredPoolPatch(t *testing.T) {
	in := updatePoolRequest{Notes: ptr("hello"), LocationID: nullable[string]{Set: true}}
	f := in.apply(poolFields{Name: "pve", Type: "zfs", LocationID: ptr("x")})
	if err := validateDiscoveredPoolPatch(&in, &f); err != nil {
		t.Fatalf("notes/location patch refused: %v", err)
	}
	if f.LocationID != nil || f.Notes != "hello" {
		t.Fatalf("patch not applied: %+v", f)
	}

	in = updatePoolRequest{Name: ptr("x"), TotalBytes: ptr(int64(1)), AssetID: nullable[string]{Set: true}, Notes: ptr("ok")}
	f = in.apply(poolFields{})
	errs := fieldErrors(t, validateDiscoveredPoolPatch(&in, &f))
	if len(errs) != 3 || errs["name"] == "" || errs["total_bytes"] == "" || errs["asset_id"] == "" {
		t.Fatalf("locked fields: %v", errs)
	}
	if got := strings.Join(in.changedFields(), ","); got != "name,asset_id,total_bytes,notes" {
		t.Fatalf("changed fields %q", got)
	}
}

func TestValidateAllocation(t *testing.T) {
	f := allocationFields{PoolID: "6F1C2A0E-1111-4222-8333-444455556666", Name: " disk-0 ", SizeBytes: 10}
	if err := validateAllocation(&f, false); err != nil {
		t.Fatal(err)
	}
	if f.PoolID != "6f1c2a0e-1111-4222-8333-444455556666" || f.Name != "disk-0" {
		t.Fatalf("not normalised %+v", f)
	}
	bad := allocationFields{SizeBytes: -1}
	errs := fieldErrors(t, validateAllocation(&bad, true))
	if errs["pool_id"] != "is required" || errs["size_bytes"] != "is required" {
		t.Fatalf("errors %v", errs)
	}
}

func TestValidateTarget(t *testing.T) {
	asset := "6f1c2a0e-1111-4222-8333-444455556666"
	manual := targetFields{Name: "PBS", Type: "pbs", CapacitySource: capacityManual, TotalBytes: 10, UsedBytes: 5,
		WarnThresholdPct: 85, Endpoint: "https://backup@pbs.example:8007"}
	if err := validateTarget(&manual, true); err != nil {
		t.Fatalf("valid manual target: %v", err)
	}

	cases := map[string]struct {
		f        targetFields
		provided bool
		fields   []string
	}{
		"agent without asset/mountpoint": {
			targetFields{Name: "a", Type: "nfs", CapacitySource: capacityAgent, WarnThresholdPct: 85},
			false, []string{"asset_id", "mountpoint"},
		},
		"agent with capacity": {
			targetFields{Name: "a", Type: "nfs", CapacitySource: capacityAgent, AssetID: &asset, Mountpoint: "/mnt/b", WarnThresholdPct: 85},
			true, []string{"total_bytes", "used_bytes"},
		},
		"relative mountpoint": {
			targetFields{Name: "a", Type: "nfs", CapacitySource: capacityAgent, AssetID: &asset, Mountpoint: "mnt", WarnThresholdPct: 85},
			false, []string{"mountpoint"},
		},
		"enums and threshold": {
			targetFields{Name: "a", Type: "tape", CapacitySource: "magic", WarnThresholdPct: 0},
			false, []string{"type", "capacity_source", "warn_threshold_pct"},
		},
		"missing capacity_source": {
			targetFields{Name: "a", Type: "s3", WarnThresholdPct: 101},
			false, []string{"capacity_source", "warn_threshold_pct"},
		},
		"manual used > total": {
			targetFields{Name: "a", Type: "s3", CapacitySource: capacityManual, TotalBytes: 1, UsedBytes: 2, WarnThresholdPct: 85},
			true, []string{"used_bytes"},
		},
		"credentials in endpoint": {
			targetFields{Name: "a", Type: "sftp", CapacitySource: capacityManual, WarnThresholdPct: 85, Endpoint: "sftp://u:secret@host"},
			false, []string{"endpoint"},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := c.f
			errs := fieldErrors(t, validateTarget(&f, c.provided))
			for _, field := range c.fields {
				if errs[field] == "" {
					t.Errorf("expected error on %s, got %v", field, errs)
				}
			}
			if len(errs) != len(c.fields) {
				t.Errorf("unexpected errors %v", errs)
			}
		})
	}

	ok := targetFields{Name: "a", Type: "nfs", CapacitySource: capacityAgent, AssetID: &asset, Mountpoint: " /mnt/b ", WarnThresholdPct: 1}
	if err := validateTarget(&ok, false); err != nil || ok.Mountpoint != "/mnt/b" {
		t.Fatalf("valid agent target: %v (%q)", err, ok.Mountpoint)
	}
}

func TestResolveTargetCapacity(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	earlier := now.Add(-time.Hour)
	a1, a2 := "a1", "a2"
	agent := targetFields{CapacitySource: capacityAgent, AssetID: &a1, Mountpoint: "/b", TotalBytes: 100, UsedBytes: 50, CapacityUpdatedAt: &earlier}

	// Unrelated edit of an agent target keeps the measurement.
	next := agent
	resolveTargetCapacity(&agent, &next, false, now)
	if next.TotalBytes != 100 || next.CapacityUpdatedAt != &earlier {
		t.Fatalf("measurement lost: %+v", next)
	}
	// Another filesystem: reset until the agent reports.
	for _, change := range []func(*targetFields){
		func(f *targetFields) { f.AssetID = &a2 },
		func(f *targetFields) { f.Mountpoint = "/c" },
	} {
		next = agent
		change(&next)
		resolveTargetCapacity(&agent, &next, false, now)
		if next.TotalBytes != 0 || next.UsedBytes != 0 || next.CapacityUpdatedAt != nil {
			t.Fatalf("stale measurement kept: %+v", next)
		}
	}
	// manual -> agent resets.
	manual := targetFields{CapacitySource: capacityManual, TotalBytes: 7, UsedBytes: 3, CapacityUpdatedAt: &earlier}
	next = manual
	next.CapacitySource, next.AssetID, next.Mountpoint = capacityAgent, &a1, "/b"
	resolveTargetCapacity(&manual, &next, false, now)
	if next.TotalBytes != 0 || next.CapacityUpdatedAt != nil {
		t.Fatalf("manual figures kept for agent: %+v", next)
	}
	// agent -> manual keeps the last measurement and its date.
	next = agent
	next.CapacitySource = capacityManual
	resolveTargetCapacity(&agent, &next, false, now)
	if next.TotalBytes != 100 || next.CapacityUpdatedAt != &earlier {
		t.Fatalf("agent -> manual: %+v", next)
	}
	// Manual figures entered now are stamped.
	next = manual
	next.TotalBytes = 9
	resolveTargetCapacity(&manual, &next, true, now)
	if next.CapacityUpdatedAt == nil || !next.CapacityUpdatedAt.Equal(now) {
		t.Fatalf("manual edit not stamped: %+v", next)
	}
	// Create without figures: unknown.
	created := targetFields{CapacitySource: capacityManual}
	resolveTargetCapacity(nil, &created, false, now)
	if created.CapacityUpdatedAt != nil {
		t.Fatalf("create without capacity stamped: %+v", created)
	}
}

func TestValidateJob(t *testing.T) {
	f := jobFields{TargetID: "6f1c2a0e-1111-4222-8333-444455556666", Name: " nightly ", Schedule: " 0 3 * * * "}
	if err := validateJob(&f); err != nil || f.Name != "nightly" || f.Schedule != "0 3 * * *" {
		t.Fatalf("valid job: %v %+v", err, f)
	}
	bad := jobFields{Name: "", Schedule: strings.Repeat("x", maxShortText+1), AssetID: ptr("x")}
	errs := fieldErrors(t, validateJob(&bad))
	for _, field := range []string{"target_id", "name", "schedule", "asset_id"} {
		if errs[field] == "" {
			t.Errorf("expected error on %s: %v", field, errs)
		}
	}
}

func TestValidateReport(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	r, err := validateReport(&reportJobRequest{Status: "success", SizeBytes: ptr(int64(42))}, now)
	if err != nil || !r.FinishedAt.Equal(now) || *r.SizeBytes != 42 {
		t.Fatalf("defaults: %v %+v", err, r)
	}
	r, err = validateReport(&reportJobRequest{Status: "failed", FinishedAt: ptr("2026-12-15T09:00:00+02:00"), Message: ptr(" disk full\n ")}, now)
	if err != nil || !r.FinishedAt.Equal(time.Date(2026, 12, 15, 7, 0, 0, 0, time.UTC)) || r.Message != "disk full" {
		t.Fatalf("explicit: %v %+v", err, r)
	}
	if r.FinishedAt.Location() != time.UTC {
		t.Fatal("finished_at not normalised to UTC")
	}
	// Small clock skew is tolerated.
	if _, err := validateReport(&reportJobRequest{Status: "running", FinishedAt: ptr(now.Add(time.Minute).Format(time.RFC3339))}, now); err != nil {
		t.Fatalf("skew: %v", err)
	}

	errs := fieldErrors(t, func() error {
		_, err := validateReport(&reportJobRequest{Status: "exploded", SizeBytes: ptr(int64(-1)),
			FinishedAt: ptr("yesterday"), Message: ptr(strings.Repeat("m", maxReportMessage+1))}, now)
		return err
	}())
	for _, field := range []string{"status", "size_bytes", "finished_at", "message"} {
		if errs[field] == "" {
			t.Errorf("expected error on %s: %v", field, errs)
		}
	}
	errs = fieldErrors(t, func() error {
		_, err := validateReport(&reportJobRequest{FinishedAt: ptr(now.Add(time.Hour).Format(time.RFC3339))}, now)
		return err
	}())
	if errs["status"] != "is required" || errs["finished_at"] == "" {
		t.Fatalf("errors %v", errs)
	}
}
