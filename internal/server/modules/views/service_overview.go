package views

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/infradash/infradash/internal/server/apitypes"
	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/internal/server/settings"
)

// overview builds the dashboard/TV overview: one batched query plus the live
// cache and the settings store (both in memory).
func (m *Module) overview(ctx context.Context) (Overview, error) {
	live := m.live.All()
	rows, err := loadOverviewRows(ctx, m.pool, liveAssetIDs(live))
	if err != nil {
		return Overview{}, err
	}
	return assembleOverview(rows, live, overviewSettings{
		InstanceName:      m.settings.String(settings.InstanceName),
		TotalCapacityMbps: m.settings.Int(settings.BandwidthTotalCapacity),
	}, m.now()), nil
}

// overviewSettings are the settings the overview depends on.
type overviewSettings struct {
	InstanceName      string
	TotalCapacityMbps int64 // 0 = sum of the servers' capacities
}

// liveAssetIDs returns the valid asset ids of the live samples (the cache is
// keyed by asset id, but a malformed key must not break the uuid[] cast).
func liveAssetIDs(live []events.LiveMetrics) []string {
	ids := make([]string, 0, len(live))
	for _, s := range live {
		if id, err := parseUUID(s.AssetID); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

// assembleOverview turns the loaded rows and live samples into the response.
// It is pure so that the counting and bandwidth rules are unit-testable.
func assembleOverview(rows overviewRows, live []events.LiveMetrics, cfg overviewSettings, now time.Time) Overview {
	o := Overview{
		GeneratedAt:  now.UTC(),
		InstanceName: cfg.InstanceName,
		Assets:       countAssets(rows.Counts),
		Problems:     nonNil(rows.Problems),
		Agents:       rows.Agents,
		Monitors:     rows.Monitors,
		Bandwidth:    liveBandwidth(rows.LiveAssets, live, cfg.TotalCapacityMbps, rows.ServerCapacityMbps),
		IPAM:         ipv4Totals(rows.V4Subnets),
		Storage:      rows.Storage,
		Backup:       rows.Backup,
		DDoS: OverviewDDoS{
			Active:       rows.DDoSActive,
			Last24h:      rows.DDoSLast24h,
			ActiveEvents: nonNil(rows.ActiveAttacks),
		},
		RecentEvents: nonNil(rows.RecentEvents),
	}
	o.Agents.Offline = max(o.Agents.Total-o.Agents.Online, 0)
	o.IPAM.Subnets = rows.Subnets
	o.Storage.UsagePct = percent(float64(o.Storage.UsedBytes), float64(o.Storage.TotalBytes))
	o.Backup.UsagePct = percent(float64(o.Backup.UsedBytes), float64(o.Backup.TotalBytes))
	return o
}

// countAssets folds (kind, status) counts; every known key is present, even
// at zero, so clients can index the maps without guards.
func countAssets(counts []kindStatusCount) OverviewAssets {
	out := OverviewAssets{ByKind: make(map[string]int, len(assetKinds)), ByStatus: make(map[string]int, len(assetStatuses))}
	for _, k := range assetKinds {
		out.ByKind[k] = 0
	}
	for _, s := range assetStatuses {
		out.ByStatus[s] = 0
	}
	for _, c := range counts {
		out.Total += c.N
		out.ByKind[c.Kind] += c.N
		out.ByStatus[c.Status] += c.N
	}
	return out
}

// liveBandwidth sums the live traffic of servers only (a VM's traffic already
// transits its host uplink, agent-protocol.md §4) and ranks servers and VMs by
// rx+tx. The capacity is the bandwidth.total_capacity_mbps setting, or the sum
// of the servers' capacities when the setting is 0.
func liveBandwidth(assets []apitypes.AssetRef, live []events.LiveMetrics, settingMbps, serversMbps int64) OverviewBandwidth {
	byID := make(map[string]apitypes.AssetRef, len(assets))
	for _, a := range assets {
		byID[a.ID] = a
	}
	out := OverviewBandwidth{CapacityMbps: serversMbps, Top: []BandwidthConsumer{}}
	if settingMbps > 0 {
		out.CapacityMbps = settingMbps
	}
	consumers := make([]BandwidthConsumer, 0, len(assets))
	for _, s := range live {
		ref, ok := byID[strings.ToLower(s.AssetID)]
		if !ok || (s.NetRxBps == nil && s.NetTxBps == nil) {
			continue
		}
		rx, tx := max(deref(s.NetRxBps), 0), max(deref(s.NetTxBps), 0)
		if ref.Kind == nodeServer {
			out.RxBps += rx
			out.TxBps += tx
		}
		consumers = append(consumers, BandwidthConsumer{Asset: ref, RxBps: rx, TxBps: tx})
	}
	slices.SortFunc(consumers, func(a, b BandwidthConsumer) int {
		return cmp.Or(cmp.Compare(b.RxBps+b.TxBps, a.RxBps+a.TxBps),
			strings.Compare(strings.ToLower(a.Asset.Name), strings.ToLower(b.Asset.Name)),
			strings.Compare(a.Asset.ID, b.Asset.ID))
	})
	if len(consumers) > overviewTopConsumers {
		consumers = consumers[:overviewTopConsumers]
	}
	out.Top = append(out.Top, consumers...)
	out.UsagePct = bandwidthUsagePct(out.RxBps, out.TxBps, out.CapacityMbps)
	return out
}

// nonNil keeps JSON lists from encoding as null.
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
