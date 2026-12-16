package telemetry

import (
	"context"
	"time"

	"github.com/M4xyll/InfraDash/internal/server/audit"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// smartHistoryLimit is how many test entries GET /assets/{id}/smart returns.
const smartHistoryLimit = 50

// smartSnapshot serves GET /assets/{id}/smart: the disks and the test
// history of one asset.
func (m *Module) smartSnapshot(ctx context.Context, assetID string) (disks []SmartDiskView, tests []SmartTestView, err error) {
	if ok, err := m.repo.assetSmartExists(ctx, assetID); err != nil {
		return nil, nil, err
	} else if !ok {
		return nil, nil, httpx.NotFound("Asset")
	}
	if disks, err = m.repo.listSmartDisks(ctx, assetID); err != nil {
		return nil, nil, err
	}
	if tests, err = m.repo.listSmartTests(ctx, assetID, smartHistoryLimit); err != nil {
		return nil, nil, err
	}
	return disks, tests, nil
}

// requestSmartTest records a self-test request (POST /assets/{id}/smart-tests).
// The agent starts it on its next report; the result is read from the
// drive's self-test log in later reports.
func (m *Module) requestSmartTest(ctx context.Context, assetID, device, typ, userID string, at time.Time) (SmartTestView, error) {
	device = cleanText(device, smartDeviceMax)
	if device == "" {
		return SmartTestView{}, httpx.FieldError("device", "Device is required")
	}
	if typ != "short" && typ != "long" {
		return SmartTestView{}, httpx.FieldError("type", "Type must be short or long")
	}
	if ok, err := m.repo.assetSmartExists(ctx, assetID); err != nil {
		return SmartTestView{}, err
	} else if !ok {
		return SmartTestView{}, httpx.NotFound("Asset")
	}
	pending, err := m.repo.hasPendingSmartTest(ctx, assetID, device)
	if err != nil {
		return SmartTestView{}, err
	}
	if pending {
		return SmartTestView{}, httpx.FieldError("device", "A test is already pending on this device")
	}
	var by *string
	if userID != "" {
		by = &userID
	}
	t, err := m.repo.insertSmartTest(ctx, assetID, device, typ, by, at)
	if err != nil {
		return SmartTestView{}, err
	}
	m.audit.Log(ctx, audit.Entry{Action: "asset.smart_test.request", TargetType: "asset", TargetID: assetID,
		Metadata: map[string]any{"device": device, "type": typ, "test_id": t.ID}})
	return t, nil
}
