package telemetry

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/pkg/protocol"
)

// smartDeviceMax is the protocol's device-name limit (/dev/nvme0n1p4…).
const smartDeviceMax = 64

// smartExpireAfter is how long a requested but never delivered/answered test
// stays pending before it is marked expired.
const smartExpireAfter = 24 * time.Hour

// smartFreshnessSlack is how far before the disk's power-on hours a test's
// power-on stamp may sit and still count as the requested run (2h: a short
// test lasts minutes; clocks only differ by the collection interval).
const smartFreshnessSlack = 2

// upsertSmartDisks stores the SMART snapshot of a report. Failures are
// secondary: the caller logs them and keeps the report.
func (r *repository) upsertSmartDisks(ctx context.Context, assetID string, disks []protocol.SmartDisk, at time.Time) error {
	for _, d := range disks {
		device := cleanText(d.Device, smartDeviceMax)
		if device == "" {
			continue
		}
		health := d.Health
		if health != "passed" && health != "failed" {
			health = "unknown"
		}
		var ltType, ltStatus string
		var ltHours *int64
		if d.LastSelfTest != nil {
			ltType = cleanText(d.LastSelfTest.Type, 32)
			ltStatus = cleanText(d.LastSelfTest.Status, 128)
			ltHours = d.LastSelfTest.PowerOnHours
		}
		_, err := r.db.Exec(ctx, `
			INSERT INTO asset_disks
			       (asset_id, device, model, serial, health, temperature_c, power_on_hours,
			        last_test_type, last_test_status, last_test_hours, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			ON CONFLICT (asset_id, device) DO UPDATE SET
			    model = EXCLUDED.model,
			    serial = EXCLUDED.serial,
			    health = EXCLUDED.health,
			    temperature_c = EXCLUDED.temperature_c,
			    power_on_hours = EXCLUDED.power_on_hours,
			    last_test_type = EXCLUDED.last_test_type,
			    last_test_status = EXCLUDED.last_test_status,
			    last_test_hours = EXCLUDED.last_test_hours,
			    updated_at = EXCLUDED.updated_at`,
			assetID, device, cleanText(d.Model, 128), cleanText(d.Serial, 128), health,
			d.TemperatureC, d.PowerOnHours, ltType, ltStatus, ltHours, at)
		if err != nil {
			return err
		}
	}
	return nil
}

// expireStaleSmartTests marks requests that were never answered after
// smartExpireAfter as expired, so the UI does not show them as pending
// forever when an agent is offline or its SMART data stops moving.
func (r *repository) expireStaleSmartTests(ctx context.Context, assetID string, at time.Time) error {
	_, err := r.db.Exec(ctx, `
		UPDATE asset_smart_tests
		   SET status = 'expired', result_at = $3, result_status = 'no result reported'
		 WHERE asset_id = $1 AND status = 'requested' AND requested_at < $2`,
		assetID, at.Add(-smartExpireAfter), at)
	return err
}

// pendingSmartTests lists the tests the agent has not acknowledged starting
// yet (delivered_at IS NULL): each is delivered once, on the next report
// answer.
func (r *repository) pendingSmartTests(ctx context.Context, assetID string) ([]protocol.SmartTestRequest, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, device, type
		  FROM asset_smart_tests
		 WHERE asset_id = $1 AND status = 'requested' AND delivered_at IS NULL
		 ORDER BY requested_at`, assetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []protocol.SmartTestRequest
	for rows.Next() {
		var t protocol.SmartTestRequest
		if err := rows.Scan(&t.ID, &t.Device, &t.Type); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// markSmartTestsDelivered flags the tests shipped in a report response as
// delivered. Mark-on-delivery means a response lost in transit loses its
// tests (documented in agent-protocol.md §5): the UI shows them as still
// pending until they expire.
func (r *repository) markSmartTestsDelivered(ctx context.Context, assetID string, ids []string, at time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := r.db.Exec(ctx, `
		UPDATE asset_smart_tests SET delivered_at = $3
		 WHERE asset_id = $1 AND id = ANY($2::uuid[]) AND delivered_at IS NULL`,
		assetID, ids, at)
	return err
}

// resolveSmartTests matches the newest self-test log entry of the reported
// disks against the pending test requests. An entry for the requested type
// and device counts as that request's result when it is fresh: its power-on
// stamp is within smartFreshnessSlack hours of the disk's current power-on
// hours (an old test log would resolve a request that never ran). "without
// error" (and variants) is success; anything else is a failure.
func (r *repository) resolveSmartTests(ctx context.Context, assetID string, disks []protocol.SmartDisk, at time.Time) error {
	for _, d := range disks {
		if d.LastSelfTest == nil {
			continue
		}
		device := cleanText(d.Device, smartDeviceMax)
		typ := cleanText(d.LastSelfTest.Type, 32)
		if device == "" || (typ != "short" && typ != "long") {
			continue
		}
		if !smartTestIsFresh(d) {
			continue
		}
		result := "failed"
		if strings.Contains(strings.ToLower(d.LastSelfTest.Status), "without error") {
			result = "done"
		}
		_, err := r.db.Exec(ctx, `
			UPDATE asset_smart_tests
			   SET status = $4, result_at = $5, result_status = $6, result_hours = $7
			 WHERE asset_id = $1 AND device = $2 AND type = $3 AND status = 'requested'`,
			assetID, device, typ, result, at,
			cleanText(d.LastSelfTest.Status, 128), d.LastSelfTest.PowerOnHours)
		if err != nil {
			return err
		}
	}
	return nil
}

// smartTestIsFresh reports whether a disk's newest self-test log entry can
// be the result of a recent request: its power-on stamp sits within
// smartFreshnessSlack hours of the disk's current power-on hours (disks
// without a power-on hours attribute always match).
func smartTestIsFresh(d protocol.SmartDisk) bool {
	if d.LastSelfTest.PowerOnHours == nil || d.PowerOnHours == nil {
		return true
	}
	return *d.LastSelfTest.PowerOnHours >= *d.PowerOnHours-smartFreshnessSlack
}

// SmartDiskView is one row of asset_disks as the API serves it.
type SmartDiskView struct {
	Device         string    `json:"device"`
	Model          string    `json:"model"`
	Serial         string    `json:"serial"`
	Health         string    `json:"health"`
	TemperatureC   *int      `json:"temperature_c"`
	PowerOnHours   *int64    `json:"power_on_hours"`
	LastTestType   string    `json:"last_test_type,omitempty"`
	LastTestStatus string    `json:"last_test_status,omitempty"`
	LastTestHours  *int64    `json:"last_test_hours,omitempty"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// SmartTestView is one row of asset_smart_tests as the API serves it.
type SmartTestView struct {
	ID           string     `json:"id"`
	Device       string     `json:"device"`
	Type         string     `json:"type"`
	Status       string     `json:"status"`
	RequestedAt  time.Time  `json:"requested_at"`
	ResultAt     *time.Time `json:"result_at,omitempty"`
	ResultStatus string     `json:"result_status,omitempty"`
	ResultHours  *int64     `json:"result_hours,omitempty"`
}

// assetSmartExists reports whether the asset exists (404 otherwise: the
// SMART data of a deleted asset goes away with it).
func (r *repository) assetSmartExists(ctx context.Context, assetID string) (bool, error) {
	var one int
	err := r.db.QueryRow(ctx, `SELECT 1 FROM assets WHERE id = $1`, assetID).Scan(&one)
	if db.IsNoRows(err) {
		return false, nil
	}
	return err == nil, err
}

// listSmartDisks serves GET /assets/{id}/smart.
func (r *repository) listSmartDisks(ctx context.Context, assetID string) ([]SmartDiskView, error) {
	rows, err := r.db.Query(ctx, `
		SELECT device, model, serial, health, temperature_c, power_on_hours,
		       last_test_type, last_test_status, last_test_hours, updated_at
		  FROM asset_disks
		 WHERE asset_id = $1
		 ORDER BY device`, assetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SmartDiskView{}
	for rows.Next() {
		var d SmartDiskView
		if err := rows.Scan(&d.Device, &d.Model, &d.Serial, &d.Health, &d.TemperatureC,
			&d.PowerOnHours, &d.LastTestType, &d.LastTestStatus, &d.LastTestHours, &d.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// listSmartTests serves the test history of GET /assets/{id}/smart.
func (r *repository) listSmartTests(ctx context.Context, assetID string, limit int) ([]SmartTestView, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, device, type, status, requested_at, result_at, result_status, result_hours
		  FROM asset_smart_tests
		 WHERE asset_id = $1
		 ORDER BY requested_at DESC
		 LIMIT $2`, assetID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SmartTestView{}
	for rows.Next() {
		var t SmartTestView
		if err := rows.Scan(&t.ID, &t.Device, &t.Type, &t.Status, &t.RequestedAt,
			&t.ResultAt, &t.ResultStatus, &t.ResultHours); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// hasPendingSmartTest reports whether a test is still pending for the asset
// and device: starting a second one while the drive is busy would fail.
func (r *repository) hasPendingSmartTest(ctx context.Context, assetID, device string) (bool, error) {
	var one int
	err := r.db.QueryRow(ctx, `
		SELECT 1 FROM asset_smart_tests
		 WHERE asset_id = $1 AND device = $2 AND status = 'requested' LIMIT 1`,
		assetID, device).Scan(&one)
	if db.IsNoRows(err) {
		return false, nil
	}
	return err == nil, err
}

// insertSmartTest records a test request; the agent receives it on its next
// report answer. The id is generated server-side (no DEFAULT column).
func (r *repository) insertSmartTest(ctx context.Context, assetID, device, typ string,
	requestedBy *string, at time.Time) (SmartTestView, error) {
	id := uuid.NewString()
	var t SmartTestView
	err := r.db.QueryRow(ctx, `
		INSERT INTO asset_smart_tests (id, asset_id, device, type, status, requested_by, requested_at)
		VALUES ($1, $2, $3, $4, 'requested', $5, $6)
		RETURNING id, device, type, status, requested_at, result_at, result_status, result_hours`,
		id, assetID, device, typ, requestedBy, at).
		Scan(&t.ID, &t.Device, &t.Type, &t.Status, &t.RequestedAt, &t.ResultAt, &t.ResultStatus, &t.ResultHours)
	return t, err
}
