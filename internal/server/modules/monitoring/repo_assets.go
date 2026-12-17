package monitoring

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/internal/server/apitypes"
	"github.com/M4xyll/InfraDash/internal/server/db"
)

// maxProblems bounds the problems list of the status summary.
const maxProblems = 500

// problemsSelect returns down/degraded assets in the Asset shape of
// docs/api.md §3, longest-lasting problem first. primary_ip is the primary
// (or first) assigned IPv4, else IPv6.
var problemsSelect = `
SELECT a.id, a.kind, a.subtype, a.parent_id, a.location_id, a.name, a.hostname, a.description, a.tags,
       a.provider, a.os, a.cpu_model, a.cpu_cores, a.memory_bytes, a.disk_bytes, a.bandwidth_capacity_mbps,
       a.hypervisor, a.image, a.source, a.external_ref, a.discovered_state,
       a.status, a.status_reason, a.status_changed_at, a.maintenance, a.monitoring,
       a.monthly_cost_cents, a.currency, a.management_url, a.attributes,
       (SELECT host(ip.address) FROM ip_addresses ip
         WHERE ip.asset_id = a.id AND ip.status = 'assigned'
         ORDER BY family(ip.address), ip.is_primary DESC, ip.address LIMIT 1),
       ag.id, ag.status, COALESCE(` + db.AgentOnlineSQL("ag") + `, false), ag.version, ag.last_seen_at,
       p.id, p.kind, p.name, p.status,
       l.id, l.name,
       (SELECT count(*) FROM assets c WHERE c.parent_id = a.id),
       a.created_at, a.updated_at,
       GREATEST(0, floor(extract(epoch FROM now() - COALESCE(a.status_changed_at, a.updated_at))))::bigint
FROM assets a
LEFT JOIN agents ag ON ag.asset_id = a.id
LEFT JOIN assets p ON p.id = a.parent_id
LEFT JOIN locations l ON l.id = a.location_id
WHERE a.status IN ('down', 'degraded')
ORDER BY COALESCE(a.status_changed_at, a.updated_at), lower(a.name), a.id
LIMIT $1`

// listProblems loads the problem assets (live metrics are added by the caller).
func listProblems(ctx context.Context, q db.Querier) ([]ProblemAsset, error) {
	rows, err := q.Query(ctx, problemsSelect, maxProblems)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ProblemAsset, error) {
		var x ProblemAsset
		a := &x.Asset
		var agID, agStatus, agVersion *string
		var agOnline bool
		var agSeen *time.Time
		var pID, pKind, pName, pStatus *string
		var lID, lName *string
		err := r.Scan(&a.ID, &a.Kind, &a.Subtype, &a.ParentID, &a.LocationID, &a.Name, &a.Hostname,
			&a.Description, &a.Tags, &a.Provider, &a.OS, &a.CPUModel, &a.CPUCores, &a.MemoryBytes,
			&a.DiskBytes, &a.BandwidthCapacityMbps, &a.Hypervisor, &a.Image, &a.Source, &a.ExternalRef,
			&a.DiscoveredState, &a.Status, &a.StatusReason, &a.StatusChangedAt, &a.Maintenance, &a.Monitoring,
			&a.MonthlyCostCents, &a.Currency, &a.ManagementURL, &a.Attributes,
			&a.PrimaryIP,
			&agID, &agStatus, &agOnline, &agVersion, &agSeen,
			&pID, &pKind, &pName, &pStatus,
			&lID, &lName,
			&a.ChildrenCount, &a.CreatedAt, &a.UpdatedAt, &x.DurationSeconds)
		if err != nil {
			return x, err
		}
		if a.Tags == nil {
			a.Tags = []string{}
		}
		if a.Attributes == nil {
			a.Attributes = map[string]string{}
		}
		if agID != nil {
			brief := &apitypes.AgentBrief{ID: *agID, Status: deref(agStatus), Online: agOnline, Version: deref(agVersion)}
			if agSeen != nil {
				s := agSeen.UTC().Format(time.RFC3339Nano)
				brief.LastSeenAt = &s
			}
			a.Agent = brief
		}
		if pID != nil {
			a.Parent = &apitypes.AssetRef{ID: *pID, Kind: deref(pKind), Name: deref(pName), Status: deref(pStatus)}
		}
		if lID != nil {
			a.Location = &apitypes.NamedRef{ID: *lID, Name: deref(lName)}
		}
		a.StatusChangedAt = utcPtr(a.StatusChangedAt)
		a.CreatedAt, a.UpdatedAt = a.CreatedAt.UTC(), a.UpdatedAt.UTC()
		return x, nil
	})
}
