package telemetry

import (
	"context"
	"time"

	"github.com/M4xyll/InfraDash/internal/server/discovery"
	"github.com/M4xyll/InfraDash/internal/server/events"
	"github.com/M4xyll/InfraDash/pkg/protocol"
)

// inventoryMaxAge is how old the last applied inventory may get before the
// server asks the agent for a fresh one.
const inventoryMaxAge = time.Hour

// checkInventoryLimits rejects inventories whose lists exceed the protocol
// limits with 413: the agent then resends its report without inventory, so
// live metrics keep flowing. Lists are authoritative, they are never
// truncated (that would delete the missing tail on reconciliation).
func checkInventoryLimits(inv *protocol.Inventory) error {
	if inv == nil {
		return nil
	}
	if len(inv.Interfaces) > protocol.MaxInterfaces || len(inv.Filesystems) > protocol.MaxFilesystems ||
		len(inv.Guests) > protocol.MaxGuests || len(inv.Containers) > protocol.MaxContainers ||
		len(inv.StoragePools) > protocol.MaxStoragePools {
		return errPayloadTooLarge
	}
	return nil
}

// trimLiveLists bounds the live (non-authoritative) lists of a report.
// Unlike inventory lists, dropping the tail only loses some rates.
func trimLiveLists(rep *protocol.Report) {
	if len(rep.Metrics.Interfaces) > protocol.MaxInterfaces {
		rep.Metrics.Interfaces = rep.Metrics.Interfaces[:protocol.MaxInterfaces]
	}
	if max := protocol.MaxGuests + protocol.MaxContainers; len(rep.Guests) > max {
		rep.Guests = rep.Guests[:max]
	}
}

// sampleFromMetrics converts host metrics into a metric_samples row.
func sampleFromMetrics(hm *protocol.HostMetrics) sampleRow {
	return sampleRow{
		CPUPct:    clampFloat(hm.CPUPercent, 0, 100),
		MemUsed:   clampU64(hm.MemoryUsed),
		MemTotal:  clampU64(hm.MemoryTotal),
		SwapUsed:  clampU64(hm.SwapUsed),
		DiskUsed:  clampU64(hm.DiskUsed),
		DiskTotal: clampU64(hm.DiskTotal),
		Load1:     clampFloat(hm.Load1, 0, 1e6),
		NetRxBps:  clampU64(hm.NetRxBps),
		NetTxBps:  clampU64(hm.NetTxBps),
		UptimeS:   clampU64(hm.UptimeSeconds),
	}
}

// liveFromSample builds the live cache entry / metrics.live payload.
func liveFromSample(assetID string, ts time.Time, s sampleRow) events.LiveMetrics {
	return events.LiveMetrics{
		AssetID: assetID, TS: ts,
		CPUPct: &s.CPUPct, MemUsed: &s.MemUsed, MemTotal: &s.MemTotal,
		DiskUsed: &s.DiskUsed, DiskTotal: &s.DiskTotal,
		NetRxBps: &s.NetRxBps, NetTxBps: &s.NetTxBps, Load1: &s.Load1,
	}
}

// interfaceRates extracts valid, de-duplicated interface rates.
func interfaceRates(in []protocol.InterfaceMetrics) []interfaceRate {
	seen := make(map[string]bool, len(in))
	out := make([]interfaceRate, 0, len(in))
	for _, it := range in {
		name := cleanText(it.Name, maxInterfaceName)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, interfaceRate{Name: name, RxBps: clampU64(it.RxBps), TxBps: clampU64(it.TxBps)})
	}
	return out
}

// needsInventory reports whether the agent should send an inventory.
func needsInventory(last *time.Time, now time.Time) bool {
	return last == nil || now.Sub(*last) > inventoryMaxAge
}

// ingest processes an authenticated, decoded report (agent-protocol.md §3).
// Failures of the agent row or the host sample fail the request (the agent
// retries); failures of the secondary steps are logged and do not prevent
// the rest of the report from being recorded.
func (m *Module) ingest(ctx context.Context, ag *reportAgent, rep *protocol.Report, ip string) (*protocol.ReportResponse, error) {
	now := m.now().UTC().Truncate(time.Second)

	if err := m.repo.touchAgent(ctx, ag.ID, now, ip, cleanText(rep.AgentVersion, maxVersionLen),
		rep.ProtocolVersion, cleanCapabilities(rep.Capabilities)); err != nil {
		return nil, err
	}
	// The tracker compares against watcher snapshot times: it needs the
	// precise clock, not the second-truncated sample time.
	if m.conns.reported(ag.ID, ag.AssetID, ag.WasOnline, m.now()) {
		m.bus.Publish(events.AgentConnectionChanged, events.AgentConnectionChangedData{
			AgentID: ag.ID, AssetID: ag.AssetID, Online: true})
	}

	sample := sampleFromMetrics(&rep.Metrics)
	if err := m.repo.insertSample(ctx, ag.AssetID, now, sample); err != nil {
		return nil, err
	}
	live := liveFromSample(ag.AssetID, now, sample)
	m.live.Set(live)
	m.bus.Publish(events.MetricsLive, live)

	// Inventory first: interfaces and guests it creates then get their
	// rates and live metrics from this very report.
	if rep.Inventory != nil {
		m.applyInventory(ctx, ag, rep.Inventory, now)
	}
	if err := m.repo.updateInterfaceRates(ctx, ag.AssetID, interfaceRates(rep.Metrics.Interfaces), now); err != nil {
		m.warn(ctx, "interfaces:"+ag.ID, "telemetry: interface rates update failed", "agent_id", ag.ID, "err", err)
	}
	if len(rep.Guests) > 0 {
		if err := m.disc.ApplyGuestReports(ctx, ag.AssetID, rep.Guests, now); err != nil {
			m.warn(ctx, "guests:"+ag.ID, "telemetry: guest metrics not applied", "agent_id", ag.ID, "err", err)
		}
	}

	// SMART: store the snapshot, then resolve pending self-test requests
	// against the (possibly newer) self-test logs it carries.
	if len(rep.Disks) > 0 {
		if err := m.repo.upsertSmartDisks(ctx, ag.AssetID, rep.Disks, now); err != nil {
			m.warn(ctx, "smart:"+ag.ID, "telemetry: SMART disks not applied", "agent_id", ag.ID, "err", err)
		} else if err := m.repo.resolveSmartTests(ctx, ag.AssetID, rep.Disks, now); err != nil {
			m.warn(ctx, "smart:"+ag.ID, "telemetry: SMART tests not resolved", "agent_id", ag.ID, "err", err)
		}
	}
	if err := m.repo.expireStaleSmartTests(ctx, ag.AssetID, now); err != nil {
		m.warn(ctx, "smart:"+ag.ID, "telemetry: SMART tests not expired", "agent_id", ag.ID, "err", err)
	}

	pending, err := m.repo.pendingSmartTests(ctx, ag.AssetID)
	if err != nil {
		m.warn(ctx, "smart:"+ag.ID, "telemetry: SMART tests not fetched", "agent_id", ag.ID, "err", err)
	}

	resp := &protocol.ReportResponse{
		Config: protocol.AgentConfig{
			ReportIntervalSeconds:    ag.ReportInterval,
			InventoryIntervalSeconds: protocol.DefaultInventorySecs,
			CollectDocker:            ag.CollectDocker,
			CollectProxmox:           ag.CollectProxmox,
		},
		ServerTime: now,
		SmartTests: pending,
		// A report that carried an inventory is never answered with a request
		// for another one, even when applying it failed: that would turn a
		// persistent reconciliation error into a full inventory every report.
		RequestInventory: rep.Inventory == nil && needsInventory(ag.LastInventoryAt, now),
	}
	if len(pending) > 0 {
		ids := make([]string, len(pending))
		for i, t := range pending {
			ids[i] = t.ID
		}
		if err := m.repo.markSmartTestsDelivered(ctx, ag.AssetID, ids, now); err != nil {
			m.warn(ctx, "smart:"+ag.ID, "telemetry: SMART tests not marked delivered", "agent_id", ag.ID, "err", err)
		}
	}
	return resp, nil
}

// applyInventory reconciles an inventory and records it on the agent. The
// collect_proxmox toggle is enforced here too: an agent whose Proxmox
// collection was disabled cannot report guests or Proxmox storages anyway.
func (m *Module) applyInventory(ctx context.Context, ag *reportAgent, inv *protocol.Inventory, now time.Time) {
	opts := discovery.ApplyOptions{Reporter: discovery.SourceAgent, IgnoreProxmox: !ag.CollectProxmox}
	if _, err := m.disc.ApplyInventory(ctx, ag.AssetID, inv, opts); err != nil {
		m.warn(ctx, "inventory:"+ag.ID, "telemetry: inventory not applied", "agent_id", ag.ID, "err", err)
		return
	}
	facts := hostFacts{
		Hostname:  cleanText(inv.Host.Hostname, maxHostFieldLen),
		OS:        cleanText(inv.Host.OS, 32),
		Arch:      cleanText(inv.Host.Arch, 32),
		MachineID: cleanText(inv.Host.MachineID, 64),
	}
	if err := m.repo.markInventory(ctx, ag.ID, now, facts); err != nil {
		m.warn(ctx, "inventory:"+ag.ID, "telemetry: recording inventory time failed", "agent_id", ag.ID, "err", err)
	}
}

// warn logs at most once per minute per key, so a persistent failure on a
// fleet reporting every few seconds does not flood the logs.
func (m *Module) warn(ctx context.Context, key, msg string, args ...any) {
	if m.warnings.allow(key, m.now()) {
		m.log.WarnContext(ctx, msg, args...)
	}
}
