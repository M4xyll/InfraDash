package telemetry

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/internal/server/httpx"
)

// assetSeries builds GET /metrics/assets/{id}: raw samples for short ranges,
// 5-minute rollups beyond, binned to at most maxPoints points.
func (m *Module) assetSeries(ctx context.Context, assetID, rangeKey string, rng time.Duration) (MetricSeries, error) {
	ok, err := m.repo.assetExists(ctx, assetID)
	if err != nil {
		return MetricSeries{}, err
	}
	if !ok {
		return MetricSeries{}, httpx.NotFound("Asset")
	}
	step := stepFor(rng)
	from := seriesWindow(m.now().UTC(), rng, step)
	points, err := m.repo.assetSeries(ctx, assetID, from, step, usesRollups(rng))
	if err != nil {
		return MetricSeries{}, err
	}
	return MetricSeries{AssetID: assetID, Range: rangeKey, StepSeconds: int64(step / time.Second), Points: points}, nil
}

// liveMetrics returns every fresh live sample, in a stable order.
func (m *Module) liveMetrics() []events.LiveMetrics {
	items := m.live.All()
	slices.SortFunc(items, func(a, b events.LiveMetrics) int { return strings.Compare(a.AssetID, b.AssetID) })
	return items
}
