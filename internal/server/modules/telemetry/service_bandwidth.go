package telemetry

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/infradash/infradash/internal/server/apitypes"
	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/settings"
)

// usagePct is max(rx, tx) / capacity in percent (2 decimals); ok is false
// when the capacity is unknown.
func usagePct(rx, tx, capacityMbps int64) (float64, bool) {
	if capacityMbps <= 0 {
		return 0, false
	}
	pct := float64(max(rx, tx)) / (float64(capacityMbps) * 1e6) * 100
	return math.Round(pct*100) / 100, true
}

// liveRates returns the live uplink rates of an asset.
func liveRates(s events.LiveMetrics) (int64, int64) {
	var rx, tx int64
	if s.NetRxBps != nil {
		rx = *s.NetRxBps
	}
	if s.NetTxBps != nil {
		tx = *s.NetTxBps
	}
	return rx, tx
}

// computeTotal sums live rates over servers only (VM traffic already
// transits the host uplink). The capacity is the configured total, or the sum
// of the servers' capacities when the setting is 0.
func computeTotal(servers []serverCapacity, live func(string) (events.LiveMetrics, bool), configuredMbps int64) BandwidthTotal {
	var t BandwidthTotal
	var sumCapacity int64
	for _, s := range servers {
		if s.CapacityMbps != nil {
			sumCapacity += *s.CapacityMbps
		}
		if sample, ok := live(s.ID); ok {
			rx, tx := liveRates(sample)
			t.RxBps += rx
			t.TxBps += tx
		}
	}
	t.CapacityMbps = configuredMbps
	if t.CapacityMbps <= 0 {
		t.CapacityMbps = sumCapacity
	}
	t.UsagePct, _ = usagePct(t.RxBps, t.TxBps, t.CapacityMbps)
	return t
}

func (m *Module) bandwidthTotal(servers []serverCapacity) BandwidthTotal {
	return computeTotal(servers, m.live.Get, m.settings.Int(settings.BandwidthTotalCapacity))
}

// bandwidthSummary builds GET /bandwidth/summary: servers and VMs with live
// data, busiest first.
func (m *Module) bandwidthSummary(ctx context.Context) (BandwidthSummary, error) {
	cands, err := m.repo.bandwidthCandidates(ctx)
	if err != nil {
		return BandwidthSummary{}, err
	}
	var servers []serverCapacity
	assets := []BandwidthAsset{}
	for _, c := range cands {
		if c.Kind == "server" {
			servers = append(servers, serverCapacity{ID: c.ID, CapacityMbps: c.CapacityMbps})
		}
		sample, ok := m.live.Get(c.ID)
		if !ok {
			continue
		}
		rx, tx := liveRates(sample)
		a := BandwidthAsset{
			Asset:    apitypes.AssetRef{ID: c.ID, Kind: c.Kind, Name: c.Name, Status: c.Status},
			ParentID: c.ParentID, LocationID: c.LocationID, RxBps: rx, TxBps: tx, CapacityMbps: c.CapacityMbps,
		}
		if c.CapacityMbps != nil {
			if pct, ok := usagePct(rx, tx, *c.CapacityMbps); ok {
				a.UsagePct = &pct
			}
		}
		assets = append(assets, a)
	}
	slices.SortFunc(assets, func(a, b BandwidthAsset) int {
		if sa, sb := a.RxBps+a.TxBps, b.RxBps+b.TxBps; sa != sb {
			if sa > sb {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Asset.Name), strings.ToLower(b.Asset.Name))
	})
	return BandwidthSummary{TS: m.now().UTC(), Total: m.bandwidthTotal(servers), Assets: assets}, nil
}

// bandwidthHistory builds GET /bandwidth/history for one asset, or for the
// total of servers when assetID is nil.
func (m *Module) bandwidthHistory(ctx context.Context, assetID *string, rangeKey string, rng time.Duration) (BandwidthHistory, error) {
	if assetID != nil {
		ok, err := m.repo.assetExists(ctx, *assetID)
		if err != nil {
			return BandwidthHistory{}, err
		}
		if !ok {
			return BandwidthHistory{}, httpx.NotFound("Asset")
		}
	}
	now := m.now().UTC()
	step := stepFor(rng)
	from := seriesWindow(now, rng, step)

	// Statistics always use 5-minute buckets, whatever the chart step.
	buckets, err := m.repo.bandwidthBuckets(ctx, assetID, statsWindow(now, rng, step))
	if err != nil {
		return BandwidthHistory{}, err
	}
	var points []BandwidthPoint
	if usesRollups(rng) {
		// The buckets start at the chart window start: re-binning them
		// yields the whole chart.
		points = rebin(buckets, step)
	} else if points, err = m.repo.bandwidthRawPoints(ctx, assetID, from, step); err != nil {
		return BandwidthHistory{}, err
	}
	return BandwidthHistory{
		AssetID: assetID, Range: rangeKey, StepSeconds: int64(step / time.Second),
		Points: points, Stats: bandwidthStats(buckets, points, now),
	}, nil
}
