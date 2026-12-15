package monitoring

import (
	"context"
	"time"

	"github.com/infradash/infradash/internal/server/events"
)

const (
	engineInterval = 5 * time.Second
	engineTimeout  = 30 * time.Second
)

// computeChanges evaluates every asset and keeps those whose status or
// reason differ from what is stored (deferred evaluations are skipped).
func computeChanges(rows []assetSignalRow) []assetStatusChange {
	var out []assetStatusChange
	for _, r := range rows {
		status, reason, ok := computeAssetStatus(r.Signals)
		if !ok || (status == r.Status && reason == r.Reason) {
			continue
		}
		out = append(out, assetStatusChange{
			ID: r.ID, Kind: r.Kind, Name: r.Name,
			FromStatus: r.Status, FromReason: r.Reason, ToStatus: status, Reason: reason,
		})
	}
	return out
}

// runEngine evaluates asset statuses every engineInterval, and sooner when
// kicked (a monitor changed status or was edited).
func (m *Module) runEngine(ctx context.Context) {
	t := time.NewTicker(engineInterval)
	defer t.Stop()
	for {
		m.safely("status engine", func() {
			if _, err := m.evaluateAssets(ctx); err != nil && ctx.Err() == nil {
				m.log.Error("monitoring: status engine pass failed", "err", err)
			}
		})
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-m.engineKick:
		}
	}
}

// kickEngine requests an early evaluation (coalesced, never blocks).
func (m *Module) kickEngine() {
	select {
	case m.engineKick <- struct{}{}:
	default:
	}
}

// evaluateAssets runs one status engine pass and returns the number of
// status transitions. Only rows whose status or reason changed are written;
// transitions are recorded and published after the write succeeded.
func (m *Module) evaluateAssets(ctx context.Context) (int, error) {
	m.engineMu.Lock()
	defer m.engineMu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, engineTimeout)
	defer cancel()

	rows, err := loadAssetSignals(ctx, m.pool, m.startedAt)
	if err != nil {
		return 0, err
	}
	changes := computeChanges(rows)
	if len(changes) == 0 {
		return 0, nil
	}
	applied, err := applyAssetStatuses(ctx, m.pool, changes)
	if err != nil {
		return 0, err
	}
	transitions := 0
	for _, c := range changes {
		if !applied[c.ID] || c.FromStatus == c.ToStatus {
			continue
		}
		transitions++
		m.bus.Publish(events.AssetStatusChanged, events.AssetStatusChangedData{
			AssetID: c.ID, Kind: c.Kind, Name: c.Name, From: c.FromStatus, To: c.ToStatus, Reason: c.Reason,
		})
	}
	if transitions > 0 {
		m.log.Debug("monitoring: asset status transitions", "count", transitions)
	}
	return transitions, nil
}
