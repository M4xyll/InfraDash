package telemetry

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

// validate checks a PATCH /agents/{id} body.
func (in *updateAgentRequest) validate() error {
	v := httpx.NewValidator()
	if in.ReportIntervalSeconds != nil {
		v.IntBetween("report_interval_seconds", *in.ReportIntervalSeconds, minReportInterval, maxReportInterval)
	}
	return v.Err()
}

// updateAgent changes the server-pushed configuration of an agent; the agent
// picks it up from the response to its next report.
func (m *Module) updateAgent(ctx context.Context, id string, in *updateAgentRequest) (Agent, error) {
	if err := in.validate(); err != nil {
		return Agent{}, err
	}
	changes := map[string]any{}
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		clear(changes)
		cur, err := lockAgent(ctx, tx, id)
		if err != nil {
			return err
		}
		interval, docker, proxmox := cur.ReportIntervalSeconds, cur.CollectDocker, cur.CollectProxmox
		if in.ReportIntervalSeconds != nil && *in.ReportIntervalSeconds != interval {
			changes["report_interval_seconds"] = map[string]any{"from": interval, "to": *in.ReportIntervalSeconds}
			interval = *in.ReportIntervalSeconds
		}
		if in.CollectDocker != nil && *in.CollectDocker != docker {
			changes["collect_docker"] = map[string]any{"from": docker, "to": *in.CollectDocker}
			docker = *in.CollectDocker
		}
		if in.CollectProxmox != nil && *in.CollectProxmox != proxmox {
			changes["collect_proxmox"] = map[string]any{"from": proxmox, "to": *in.CollectProxmox}
			proxmox = *in.CollectProxmox
		}
		if len(changes) == 0 {
			return nil
		}
		return updateAgentConfig(ctx, tx, id, interval, docker, proxmox)
	})
	if err != nil {
		return Agent{}, err
	}
	ag, err := getAgent(ctx, m.pool, id)
	if err != nil {
		return Agent{}, err
	}
	if len(changes) > 0 {
		m.audit.Log(ctx, audit.Entry{Action: "agent.update", TargetType: "agent", TargetID: id,
			Metadata: map[string]any{"asset_id": ag.Asset.ID, "asset_name": ag.Asset.Name, "changes": changes}})
	}
	return ag, nil
}

// revokeAgent revokes an agent's secret: its next report is refused and the
// asset can be enrolled again. Revoking twice is a no-op.
func (m *Module) revokeAgent(ctx context.Context, id string) (Agent, error) {
	if _, err := getAgent(ctx, m.pool, id); err != nil {
		return Agent{}, err
	}
	changed, err := m.repo.revokeAgent(ctx, id)
	if err != nil {
		return Agent{}, err
	}
	ag, err := getAgent(ctx, m.pool, id)
	if err != nil {
		return Agent{}, err
	}
	if changed {
		m.audit.Log(ctx, audit.Entry{Action: "agent.revoke", TargetType: "agent", TargetID: id,
			Metadata: map[string]any{"asset_id": ag.Asset.ID, "asset_name": ag.Asset.Name}})
	}
	return ag, nil
}

// deleteAgent removes an agent; its asset and history are kept.
func (m *Module) deleteAgent(ctx context.Context, id string) error {
	ag, err := getAgent(ctx, m.pool, id)
	if err != nil {
		return err
	}
	deleted, err := m.repo.deleteAgent(ctx, id)
	if err != nil {
		return err
	}
	if !deleted {
		return httpx.NotFound("Agent")
	}
	m.audit.Log(ctx, audit.Entry{Action: "agent.delete", TargetType: "agent", TargetID: id,
		Metadata: map[string]any{"asset_id": ag.Asset.ID, "asset_name": ag.Asset.Name, "status": ag.Status}})
	return nil
}
