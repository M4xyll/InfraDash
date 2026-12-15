package telemetry

import (
	"net/http"

	"github.com/infradash/infradash/internal/server/httpx"
)

// Default ranges when the "range" parameter is absent.
const (
	defaultSeriesRange    = "1h"
	defaultBandwidthRange = "24h"
)

// handleAssetSeries serves GET /metrics/assets/{id}?range.
func (m *Module) handleAssetSeries(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathUUID(r, "id")
	if err != nil {
		return err
	}
	key, rng, err := httpx.QueryRange(r, defaultSeriesRange)
	if err != nil {
		return err
	}
	out, err := m.assetSeries(r.Context(), id, key, rng)
	if err != nil {
		return err
	}
	httpx.OK(w, out)
	return nil
}

// handleLive serves GET /metrics/live.
func (m *Module) handleLive(w http.ResponseWriter, r *http.Request) error {
	httpx.OK(w, httpx.NewItems(m.liveMetrics()))
	return nil
}

// handleBandwidthSummary serves GET /bandwidth/summary.
func (m *Module) handleBandwidthSummary(w http.ResponseWriter, r *http.Request) error {
	out, err := m.bandwidthSummary(r.Context())
	if err != nil {
		return err
	}
	httpx.OK(w, out)
	return nil
}

// handleBandwidthHistory serves GET /bandwidth/history?asset_id&range.
func (m *Module) handleBandwidthHistory(w http.ResponseWriter, r *http.Request) error {
	assetID, err := httpx.QueryUUID(r, "asset_id")
	if err != nil {
		return err
	}
	key, rng, err := httpx.QueryRange(r, defaultBandwidthRange)
	if err != nil {
		return err
	}
	var idPtr *string
	if assetID != "" {
		idPtr = &assetID
	}
	out, err := m.bandwidthHistory(r.Context(), idPtr, key, rng)
	if err != nil {
		return err
	}
	httpx.OK(w, out)
	return nil
}
