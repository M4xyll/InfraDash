package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
)

// seedStorage checks the pools the inventories discovered, annotates them,
// and declares the manual pools of the KVM hosts with their allocations.
func (s *Seeder) seedStorage(ctx context.Context) error {
	pools, err := ListAll[apiPool](ctx, s.C, "/storage/pools")
	if err != nil {
		return err
	}
	byRef := map[string]string{}
	for _, p := range pools {
		if p.ExternalRef != nil {
			byRef[*p.ExternalRef] = p.ID
		}
	}
	for _, p := range s.P.Pools {
		if p.Source == SourceManual {
			body := map[string]any{
				"name": p.Name, "type": p.Type, "asset_id": s.idPtr(p.Host), "location_id": s.idPtr("loc:" + p.Location),
				"total_bytes": p.Total, "used_bytes": p.Used, "shared": p.Shared, "content": nonNilStrings(p.Content),
				"enabled": true, "notes": p.Notes,
			}
			var out idRef
			if err := s.post(ctx, "/storage/pools", body, &out); err != nil {
				return fmt.Errorf("pool %s: %w", p.Key, err)
			}
			s.ids[p.Key] = out.ID
			continue
		}
		ref := p.Ref
		if p.Host != "" {
			ref = protocol.NamespacedRef(s.id(p.Host), p.Ref)
		}
		id := byRef[ref]
		if id == "" {
			return fmt.Errorf("pool %s was not discovered (reference %s)", p.Key, ref)
		}
		s.ids[p.Key] = id
		// Shared storages have no host, hence no inherited location.
		edit := map[string]any{}
		if p.Notes != "" {
			edit["notes"] = p.Notes
		}
		if p.Host == "" && p.Location != "" {
			edit["location_id"] = s.idPtr("loc:" + p.Location)
		}
		if len(edit) > 0 {
			if err := s.patch(ctx, "/storage/pools/"+id, edit, nil); err != nil {
				return fmt.Errorf("pool %s: %w", p.Key, err)
			}
		}
	}
	for _, a := range s.P.Allocs {
		if err := s.post(ctx, "/storage/allocations", map[string]any{
			"pool_id": s.id(a.Pool), "asset_id": s.idPtr(a.Asset), "name": a.Name, "size_bytes": a.Size, "notes": a.Notes,
		}, nil); err != nil {
			return fmt.Errorf("allocation %s: %w", a.Name, err)
		}
	}
	return nil
}

// seedBackups creates the targets and jobs, reports their last runs the way
// a backup script would (POST /backups/jobs/{id}/report), then has the agent
// of an agent-measured target send its inventory so the capacity appears.
func (s *Seeder) seedBackups(ctx context.Context) error {
	for _, t := range s.P.Targets {
		body := map[string]any{
			"name": t.Name, "type": t.Type, "asset_id": s.idPtr(t.Asset), "location_id": s.idPtr("loc:" + t.Location),
			"provider": t.Provider, "endpoint": t.Endpoint, "capacity_source": t.CapacitySource,
			"mountpoint": t.Mountpoint, "warn_threshold_pct": t.Warn, "notes": t.Notes,
		}
		if t.CapacitySource == "manual" {
			body["total_bytes"], body["used_bytes"] = t.Total, t.Used
		}
		var out idRef
		if err := s.post(ctx, "/backups/targets", body, &out); err != nil {
			return fmt.Errorf("target %s: %w", t.Name, err)
		}
		s.ids[t.Key] = out.ID
	}
	for _, j := range s.P.Jobs {
		var out idRef
		if err := s.post(ctx, "/backups/jobs", map[string]any{
			"target_id": s.id(j.Target), "asset_id": s.idPtr(j.Asset), "name": j.Name,
			"schedule": j.Schedule, "retention": j.Retention, "enabled": j.Enabled,
		}, &out); err != nil {
			return fmt.Errorf("job %s: %w", j.Name, err)
		}
		s.ids[j.Key] = out.ID
		if j.LastStatus == "" {
			continue
		}
		report := map[string]any{"status": j.LastStatus, "message": j.LastMessage,
			"finished_at": s.Now.Add(-j.LastRunAgo).Format(time.RFC3339)}
		if j.LastSize > 0 {
			report["size_bytes"] = j.LastSize
		}
		if err := s.post(ctx, "/backups/jobs/"+out.ID+"/report", report, nil); err != nil {
			return fmt.Errorf("job %s report: %w", j.Name, err)
		}
	}
	return s.refreshAgentTargets(ctx)
}

func (s *Seeder) refreshAgentTargets(ctx context.Context) error {
	for _, t := range s.P.Targets {
		if t.CapacitySource != "agent" {
			continue
		}
		for _, h := range s.P.AgentHosts() {
			if h.Host.Key == t.Asset {
				if _, err := s.EnsureAgent(ctx, h, true); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
