package telemetry

import (
	"context"
	"time"

	"github.com/infradash/infradash/internal/server/db"
)

// reportAgent is the authenticated agent of a report.
type reportAgent struct {
	ID              string
	AssetID         string
	WasOnline       bool
	ReportInterval  int
	CollectDocker   bool
	CollectProxmox  bool
	LastInventoryAt *time.Time
}

// agentByTokenHash authenticates an agent secret (active agents only).
func (r *repository) agentByTokenHash(ctx context.Context, hash []byte) (reportAgent, bool, error) {
	var a reportAgent
	err := r.db.QueryRow(ctx, `
		SELECT ag.id, ag.asset_id, `+db.AgentOnlineSQL("ag")+`, ag.report_interval_seconds,
		       ag.collect_docker, ag.collect_proxmox, ag.last_inventory_at
		  FROM agents ag
		 WHERE ag.token_hash = $1 AND ag.status = 'active'`, hash).
		Scan(&a.ID, &a.AssetID, &a.WasOnline, &a.ReportInterval, &a.CollectDocker, &a.CollectProxmox, &a.LastInventoryAt)
	if db.IsNoRows(err) {
		return a, false, nil
	}
	return a, err == nil, err
}

// touchAgent records a report. capabilities nil keeps the stored list (older
// agents omit it when empty); ip "" keeps the last known address.
func (r *repository) touchAgent(ctx context.Context, id string, at time.Time, ip, version string,
	protocolVersion int, capabilities []string) error {
	var ipArg *string
	if ip != "" {
		ipArg = &ip
	}
	_, err := r.db.Exec(ctx, `
		UPDATE agents
		   SET last_seen_at = $2, last_ip = COALESCE($3::inet, last_ip), version = $4, protocol_version = $5,
		       capabilities = COALESCE($6::text[], capabilities)
		 WHERE id = $1`, id, at, ipArg, version, protocolVersion, capabilities)
	return err
}

// sampleRow is one metric_samples row.
type sampleRow struct {
	CPUPct    float64
	MemUsed   int64
	MemTotal  int64
	SwapUsed  int64
	DiskUsed  int64
	DiskTotal int64
	Load1     float64
	NetRxBps  int64
	NetTxBps  int64
	UptimeS   int64
}

// insertSample stores a host sample. A second report within the same second
// is ignored (primary key asset_id, ts) rather than failing.
func (r *repository) insertSample(ctx context.Context, assetID string, ts time.Time, s sampleRow) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO metric_samples (asset_id, ts, cpu_pct, mem_used, mem_total, swap_used, disk_used, disk_total,
		                            load1, net_rx_bps, net_tx_bps, uptime_s)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		ON CONFLICT (asset_id, ts) DO NOTHING`,
		assetID, ts, s.CPUPct, s.MemUsed, s.MemTotal, s.SwapUsed, s.DiskUsed, s.DiskTotal,
		s.Load1, s.NetRxBps, s.NetTxBps, s.UptimeS)
	return err
}

// interfaceRate is the live rate of one interface.
type interfaceRate struct {
	Name  string
	RxBps int64
	TxBps int64
}

// updateInterfaceRates updates the rates of the asset's known interfaces.
// Rows are defined by the inventory (discovery mirrors its list): an
// interface only seen in the live metrics gets no row, otherwise the next
// inventory would delete it again and the UI would show a half-empty row in
// between. Only rates are touched: inventory owns the other columns.
func (r *repository) updateInterfaceRates(ctx context.Context, assetID string, rates []interfaceRate, at time.Time) error {
	if len(rates) == 0 {
		return nil
	}
	names := make([]string, len(rates))
	rx := make([]int64, len(rates))
	tx := make([]int64, len(rates))
	for i, it := range rates {
		names[i], rx[i], tx[i] = it.Name, it.RxBps, it.TxBps
	}
	_, err := r.db.Exec(ctx, `
		UPDATE asset_interfaces i
		   SET rx_bps = x.rx, tx_bps = x.tx, updated_at = $5
		  FROM unnest($2::text[], $3::bigint[], $4::bigint[]) AS x(name, rx, tx)
		 WHERE i.asset_id = $1 AND i.name = x.name`,
		assetID, names, rx, tx, at)
	return err
}

// hostFacts are the agent columns refreshed from an inventory.
type hostFacts struct {
	Hostname  string
	OS        string
	Arch      string
	MachineID string
}

// markInventory records a successfully applied inventory.
func (r *repository) markInventory(ctx context.Context, id string, at time.Time, h hostFacts) error {
	_, err := r.db.Exec(ctx, `
		UPDATE agents SET last_inventory_at = $2, hostname = $3, os = $4, arch = $5, machine_id = $6
		 WHERE id = $1`, id, at, h.Hostname, h.OS, h.Arch, h.MachineID)
	return err
}
