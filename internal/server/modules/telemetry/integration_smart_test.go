package telemetry

import (
	"net/http"
	"testing"
	"time"

	"github.com/M4xyll/InfraDash/pkg/protocol"
)

// smartReport returns a report carrying a SMART snapshot for /dev/sda and
// /dev/nvme0n1.
func smartReport() protocol.Report {
	rep := sampleReport()
	hours := int64(4200)
	temp := 38
	rep.Disks = []protocol.SmartDisk{
		{Device: "/dev/sda", Model: "WDC WD40EFRX", Serial: "WD-abc", Health: "passed",
			TemperatureC: &temp, PowerOnHours: &hours,
			LastSelfTest: &protocol.SmartSelfTest{Type: "short", Status: "Completed without error", PowerOnHours: &hours}},
		{Device: "/dev/nvme0n1", Model: "Samsung SSD 990", Serial: "S6Z1", Health: "failed"},
	}
	return rep
}

func TestSmartDisksIngestion(t *testing.T) {
	h := newHarness(t)
	ag := h.enrolledAgent("smart-01")

	// A report with disks stores them (live-only data, not the inventory).
	h.report(ag.AgentToken, smartReport())
	var health, model string
	var hours int64
	h.scalar(&health, `SELECT health FROM asset_disks WHERE asset_id = $1 AND device = '/dev/sda'`, ag.AssetID)
	h.scalar(&model, `SELECT model FROM asset_disks WHERE asset_id = $1 AND device = '/dev/sda'`, ag.AssetID)
	h.scalar(&hours, `SELECT power_on_hours FROM asset_disks WHERE asset_id = $1 AND device = '/dev/sda'`, ag.AssetID)
	if health != "passed" || model != "WDC WD40EFRX" || hours != 4200 {
		t.Fatalf("disk row health=%s model=%s hours=%d", health, model, hours)
	}
	h.scalar(&health, `SELECT health FROM asset_disks WHERE asset_id = $1 AND device = '/dev/nvme0n1'`, ag.AssetID)
	if health != "failed" {
		t.Fatalf("nvme health=%s", health)
	}

	// The snapshot is refreshed, not duplicated, by the next report.
	rep := smartReport()
	temp := 41
	rep.Disks[0].TemperatureC = &temp
	h.report(ag.AgentToken, rep)
	var n int
	h.scalar(&n, `SELECT count(*) FROM asset_disks WHERE asset_id = $1`, ag.AssetID)
	h.scalar(&temp, `SELECT temperature_c FROM asset_disks WHERE asset_id = $1 AND device = '/dev/sda'`, ag.AssetID)
	if n != 2 || temp != 41 {
		t.Fatalf("rows=%d temp=%d", n, temp)
	}

	// A report without disks keeps the stored snapshot.
	h.report(ag.AgentToken, sampleReport())
	h.scalar(&n, `SELECT count(*) FROM asset_disks WHERE asset_id = $1`, ag.AssetID)
	if n != 2 {
		t.Fatalf("rows after empty report=%d", n)
	}
}

func TestSmartTestLifecycle(t *testing.T) {
	h := newHarness(t)
	ag := h.enrolledAgent("smart-02")
	assetID := ag.AssetID

	// Unknown asset → 404; bad type → 422.
	h.admin.Do(http.MethodPost, "/api/v1/assets/"+assetID+"/smart-tests",
		map[string]any{"device": "/dev/sda", "type": "medium"}).Expect(t, http.StatusUnprocessableEntity)
	h.admin.Do(http.MethodPost, "/api/v1/assets/00000000-0000-0000-0000-000000000001/smart-tests",
		map[string]any{"device": "/dev/sda", "type": "short"}).Expect(t, http.StatusNotFound)

	// First report stores the disks (needed for the freshness resolution
	// below to have a pending request to resolve).
	rep := smartReport()
	rep.Disks = rep.Disks[:1] // /dev/sda only
	h.report(ag.AgentToken, rep)

	// Request a short test through the API.
	var created SmartTestView
	h.admin.Do(http.MethodPost, "/api/v1/assets/"+assetID+"/smart-tests",
		map[string]any{"device": "/dev/sda", "type": "short"}).Expect(t, http.StatusCreated).JSON(t, &created)
	if created.Status != "requested" || created.Device != "/dev/sda" || created.ID == "" {
		t.Fatalf("created %+v", created)
	}

	// A second pending test on the same device is rejected.
	h.admin.Do(http.MethodPost, "/api/v1/assets/"+assetID+"/smart-tests",
		map[string]any{"device": "/dev/sda", "type": "long"}).Expect(t, http.StatusUnprocessableEntity)

	// The next report answer delivers the request once (mark-on-delivery).
	out := h.report(ag.AgentToken, sampleReport())
	if len(out.SmartTests) != 1 || out.SmartTests[0].ID != created.ID {
		t.Fatalf("smart tests delivered %+v", out.SmartTests)
	}
	out = h.report(ag.AgentToken, sampleReport())
	if len(out.SmartTests) != 0 {
		t.Fatalf("smart tests delivered twice: %+v", out.SmartTests)
	}

	// The self-test log of a later report resolves the request. The log
	// entry is fresh: its power-on stamp is within the slack of the disk's
	// current hours.
	newHours := int64(4201)
	rep = smartReport()
	rep.Disks[0].PowerOnHours = &newHours
	rep.Disks[0].LastSelfTest = &protocol.SmartSelfTest{Type: "short", Status: "Completed without error", PowerOnHours: &newHours}
	h.report(ag.AgentToken, rep)
	var status, resultStatus string
	h.scalar(&status, `SELECT status FROM asset_smart_tests WHERE id = $1`, created.ID)
	h.scalar(&resultStatus, `SELECT result_status FROM asset_smart_tests WHERE id = $1`, created.ID)
	if status != "done" || resultStatus != "Completed without error" {
		t.Fatalf("resolved status=%s result=%s", status, resultStatus)
	}

	// GET /assets/{id}/smart serves the snapshot and the history.
	var snap struct {
		Disks []SmartDiskView `json:"disks"`
		Tests []SmartTestView `json:"tests"`
	}
	h.admin.Do(http.MethodGet, "/api/v1/assets/"+assetID+"/smart", nil).Expect(t, http.StatusOK).JSON(t, &snap)
	if len(snap.Disks) != 2 || len(snap.Tests) != 1 || snap.Tests[0].ID != created.ID {
		t.Fatalf("snapshot %+v", snap)
	}

	// A failed self-test resolves as failed.
	var second SmartTestView
	h.admin.Do(http.MethodPost, "/api/v1/assets/"+assetID+"/smart-tests",
		map[string]any{"device": "/dev/sda", "type": "long"}).Expect(t, http.StatusCreated).JSON(t, &second)
	doneHours := int64(4262)
	rep = smartReport()
	rep.Disks[0].PowerOnHours = &doneHours
	rep.Disks[0].LastSelfTest = &protocol.SmartSelfTest{Type: "long", Status: "Completed: read failure", PowerOnHours: &doneHours}
	h.report(ag.AgentToken, rep)
	h.scalar(&status, `SELECT status FROM asset_smart_tests WHERE id = $1`, second.ID)
	if status != "failed" {
		t.Fatalf("failed test status=%s", status)
	}

	// Stale requests (never answered) expire on the next report.
	var stale string
	h.scalar(&stale, `INSERT INTO asset_smart_tests (id, asset_id, device, type, status, requested_at)
		VALUES (gen_random_uuid(), $1, '/dev/sda', 'short', 'requested', now() - interval '2 days') RETURNING id`, assetID)
	h.report(ag.AgentToken, sampleReport())
	h.scalar(&status, `SELECT status FROM asset_smart_tests WHERE id = $1`, stale)
	if status != "expired" {
		t.Fatalf("stale status=%s", status)
	}
}

func TestSmartStaleSelfTestDoesNotResolve(t *testing.T) {
	h := newHarness(t)
	ag := h.enrolledAgent("smart-03")
	rep := smartReport()
	rep.Disks = rep.Disks[:1]
	h.report(ag.AgentToken, rep)

	var created SmartTestView
	h.admin.Do(http.MethodPost, "/api/v1/assets/"+ag.AssetID+"/smart-tests",
		map[string]any{"device": "/dev/sda", "type": "short"}).Expect(t, http.StatusCreated).JSON(t, &created)

	// An old log entry (hours far behind the disk's current hours) is not
	// the answer to the request: the test stays requested.
	oldHours := int64(1000)
	rep = smartReport()
	rep.Disks[0].LastSelfTest = &protocol.SmartSelfTest{Type: "short", Status: "Completed without error", PowerOnHours: &oldHours}
	h.report(ag.AgentToken, rep)
	var status string
	h.scalar(&status, `SELECT status FROM asset_smart_tests WHERE id = $1`, created.ID)
	if status != "requested" {
		t.Fatalf("stale log resolved request: %s", status)
	}
}

func TestSmartPermissions(t *testing.T) {
	h := newHarness(t)
	ag := h.enrolledAgent("smart-04")
	v := h.viewer() // viewer role: assets:read, no assets:write

	v.Do(http.MethodGet, "/api/v1/assets/"+ag.AssetID+"/smart", nil).Expect(t, http.StatusOK)
	v.Do(http.MethodPost, "/api/v1/assets/"+ag.AssetID+"/smart-tests",
		map[string]any{"device": "/dev/sda", "type": "short"}).Expect(t, http.StatusForbidden)
}

// smartHistoryLimit guards the response size; more entries stay readable by
// trimming nothing (the DB query is LIMITed).
func TestSmartHistoryLimit(t *testing.T) {
	h := newHarness(t)
	ag := h.enrolledAgent("smart-05")
	for i := 0; i < smartHistoryLimit+5; i++ {
		h.exec(`INSERT INTO asset_smart_tests (id, asset_id, device, type, status, requested_at, result_at, result_status)
			VALUES (gen_random_uuid(), $1, '/dev/sda', 'short', 'done', $2, $2, 'Completed without error')`,
			ag.AssetID, time.Now().UTC().Add(-time.Duration(i)*time.Minute))
	}
	var snap struct {
		Disks []SmartDiskView `json:"disks"`
		Tests []SmartTestView `json:"tests"`
	}
	h.admin.Do(http.MethodGet, "/api/v1/assets/"+ag.AssetID+"/smart", nil).Expect(t, http.StatusOK).JSON(t, &snap)
	if len(snap.Tests) != smartHistoryLimit {
		t.Fatalf("history=%d want %d", len(snap.Tests), smartHistoryLimit)
	}
}
