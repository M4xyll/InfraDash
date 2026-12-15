package telemetry

import (
	"time"

	"github.com/infradash/infradash/internal/server/apitypes"
)

// MetricPoint is one bucket of an asset metric series (docs/api.md §6).
type MetricPoint struct {
	TS        time.Time `json:"ts"`
	CPUPct    *float64  `json:"cpu_pct"`
	MemUsed   *int64    `json:"mem_used"`
	MemTotal  *int64    `json:"mem_total"`
	DiskUsed  *int64    `json:"disk_used"`
	DiskTotal *int64    `json:"disk_total"`
	NetRxBps  *int64    `json:"net_rx_bps"`
	NetTxBps  *int64    `json:"net_tx_bps"`
	Load1     *float64  `json:"load1"`
}

// MetricSeries is the response of GET /metrics/assets/{id}.
type MetricSeries struct {
	AssetID     string        `json:"asset_id"`
	Range       string        `json:"range"`
	StepSeconds int64         `json:"step_seconds"`
	Points      []MetricPoint `json:"points"`
}

// BandwidthAsset is one row of the bandwidth summary.
type BandwidthAsset struct {
	Asset        apitypes.AssetRef `json:"asset"`
	ParentID     *string           `json:"parent_id"`
	LocationID   *string           `json:"location_id"`
	RxBps        int64             `json:"rx_bps"`
	TxBps        int64             `json:"tx_bps"`
	CapacityMbps *int64            `json:"capacity_mbps"`
	UsagePct     *float64          `json:"usage_pct"`
}

// BandwidthTotal is the aggregate of the bandwidth summary (servers only).
type BandwidthTotal struct {
	RxBps        int64   `json:"rx_bps"`
	TxBps        int64   `json:"tx_bps"`
	CapacityMbps int64   `json:"capacity_mbps"`
	UsagePct     float64 `json:"usage_pct"`
}

// BandwidthSummary is the response of GET /bandwidth/summary.
type BandwidthSummary struct {
	TS     time.Time        `json:"ts"`
	Total  BandwidthTotal   `json:"total"`
	Assets []BandwidthAsset `json:"assets"`
}

// BandwidthPoint is one bucket of a bandwidth history.
type BandwidthPoint struct {
	TS    time.Time `json:"ts"`
	RxBps int64     `json:"rx_bps"`
	TxBps int64     `json:"tx_bps"`
}

// BandwidthStats summarises a bandwidth history (bits/s and bytes).
type BandwidthStats struct {
	RxAvg   int64 `json:"rx_avg"`
	TxAvg   int64 `json:"tx_avg"`
	RxMax   int64 `json:"rx_max"`
	TxMax   int64 `json:"tx_max"`
	RxP95   int64 `json:"rx_p95"`
	TxP95   int64 `json:"tx_p95"`
	RxBytes int64 `json:"rx_bytes"`
	TxBytes int64 `json:"tx_bytes"`
}

// BandwidthHistory is the response of GET /bandwidth/history.
type BandwidthHistory struct {
	AssetID     *string          `json:"asset_id"`
	Range       string           `json:"range"`
	StepSeconds int64            `json:"step_seconds"`
	Points      []BandwidthPoint `json:"points"`
	Stats       BandwidthStats   `json:"stats"`
}
