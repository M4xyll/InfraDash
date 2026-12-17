package inventory

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/internal/server/apitypes"
	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// primaryIPJoin selects the address shown as primary_ip (docs/api.md §3):
// the primary (or else lowest) assigned IPv4, else the primary (or else
// lowest) IPv6. The same ordering is used by monitoring (status problems) and
// views (topology, search) so every page shows the same address. It is
// lateral on the asset "a".
const primaryIPJoin = `LEFT JOIN LATERAL (
        SELECT host(ip.address) AS address
          FROM ip_addresses ip
         WHERE ip.asset_id = a.id AND ip.status = 'assigned'
         ORDER BY family(ip.address), ip.is_primary DESC, ip.address
         LIMIT 1) pip ON true`

// assetSelect selects every column read by scanAsset (asset aliased "a").
// Callers append WHERE / ORDER BY / LIMIT clauses.
var assetSelect = `SELECT a.id, a.kind, a.subtype, a.parent_id, a.location_id, a.name, a.hostname,
       a.description, a.tags, a.provider, a.os, a.cpu_model, a.cpu_cores, a.memory_bytes,
       a.disk_bytes, a.bandwidth_capacity_mbps, a.hypervisor, a.image, a.source, a.external_ref,
       a.discovered_state, a.status, a.status_reason, a.status_changed_at, a.maintenance, a.monitoring,
       a.monthly_cost_cents, a.currency, a.management_url, a.attributes,
       pip.address,
       ag.id, ag.status, ` + db.AgentOnlineSQL("ag") + `, ag.version, ag.last_seen_at,
       p.id, p.kind, p.name, p.status,
       l.id, l.name,
       (SELECT count(*) FROM assets c WHERE c.parent_id = a.id),
       a.created_at, a.updated_at
  FROM assets a
  LEFT JOIN agents ag ON ag.asset_id = a.id
  LEFT JOIN assets p ON p.id = a.parent_id
  LEFT JOIN locations l ON l.id = a.location_id
  ` + primaryIPJoin

// scanAsset scans one row produced by assetSelect. live is left nil: it is
// decorated from the live cache by the service.
func scanAsset(row pgx.Row) (Asset, error) {
	var (
		a                               Asset
		attrs                           []byte
		agID, agStatus, agVersion       *string
		agOnline                        *bool
		agSeen                          *time.Time
		pID, pKind, pName, pStatus, lID *string
		lName                           *string
	)
	err := row.Scan(&a.ID, &a.Kind, &a.Subtype, &a.ParentID, &a.LocationID, &a.Name, &a.Hostname,
		&a.Description, &a.Tags, &a.Provider, &a.OS, &a.CPUModel, &a.CPUCores, &a.MemoryBytes,
		&a.DiskBytes, &a.BandwidthCapacityMbps, &a.Hypervisor, &a.Image, &a.Source, &a.ExternalRef,
		&a.DiscoveredState, &a.Status, &a.StatusReason, &a.StatusChangedAt, &a.Maintenance, &a.Monitoring,
		&a.MonthlyCostCents, &a.Currency, &a.ManagementURL, &attrs,
		&a.PrimaryIP,
		&agID, &agStatus, &agOnline, &agVersion, &agSeen,
		&pID, &pKind, &pName, &pStatus,
		&lID, &lName,
		&a.ChildrenCount,
		&a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		return Asset{}, err
	}
	if a.Tags == nil {
		a.Tags = []string{}
	}
	a.Attributes = decodeAttributes(attrs)
	if a.StatusChangedAt != nil {
		t := a.StatusChangedAt.UTC()
		a.StatusChangedAt = &t
	}
	a.CreatedAt, a.UpdatedAt = a.CreatedAt.UTC(), a.UpdatedAt.UTC()
	if agID != nil {
		a.Agent = &apitypes.AgentBrief{ID: *agID, Status: deref(agStatus), Online: agOnline != nil && *agOnline,
			Version: deref(agVersion), LastSeenAt: formatTime(agSeen)}
	}
	if pID != nil {
		a.Parent = &apitypes.AssetRef{ID: *pID, Kind: deref(pKind), Name: deref(pName), Status: deref(pStatus)}
	}
	if lID != nil {
		a.Location = &apitypes.NamedRef{ID: *lID, Name: deref(lName)}
	}
	return a, nil
}

// decodeAttributes decodes the attributes jsonb into a string map. Values
// that are not strings (written outside this module) are rendered as JSON so
// the response keeps the Record<string, string> contract.
func decodeAttributes(raw []byte) map[string]string {
	out := map[string]string{}
	if len(raw) == 0 {
		return out
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return out
	}
	for k, v := range m {
		var s string
		if err := json.Unmarshal(v, &s); err == nil {
			out[k] = s
			continue
		}
		out[k] = string(v)
	}
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func formatTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339Nano)
	return &s
}

func errAssetNotFound() *httpx.Error { return httpx.NotFound("Asset") }

// getAsset loads one asset in its API shape; 404 when missing.
func getAsset(ctx context.Context, q db.Querier, id string) (Asset, error) {
	a, err := scanAsset(q.QueryRow(ctx, assetSelect+` WHERE a.id = $1`, id))
	if db.IsNoRows(err) {
		return Asset{}, errAssetNotFound()
	}
	return a, err
}

// queryAssets runs assetSelect with a suffix (WHERE/ORDER BY/LIMIT).
func queryAssets(ctx context.Context, q db.Querier, suffix string, args ...any) ([]Asset, error) {
	rows, err := q.Query(ctx, assetSelect+suffix, args...)
	if err != nil {
		return nil, fmt.Errorf("query assets: %w", err)
	}
	defer rows.Close()
	out := []Asset{}
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// assetKey identifies an asset in events.
type assetKey struct {
	ID   string
	Kind string
}

// queryAssetKeys runs a query returning (id, kind) rows.
func queryAssetKeys(ctx context.Context, q db.Querier, sql string, args ...any) ([]assetKey, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []assetKey{}
	for rows.Next() {
		var k assetKey
		if err := rows.Scan(&k.ID, &k.Kind); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}
