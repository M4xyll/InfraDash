package views

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/internal/server/apitypes"
	"github.com/M4xyll/InfraDash/internal/server/db"
)

// overviewRows is everything the overview needs from the database.
type overviewRows struct {
	Counts             []kindStatusCount
	ServerCapacityMbps int64
	Problems           []OverviewProblem
	Agents             OverviewAgents
	Monitors           OverviewMonitors
	V4Subnets          []v4SubnetUse
	Subnets            int
	Storage            OverviewStorage
	Backup             OverviewBackup
	DDoSActive         int
	DDoSLast24h        int
	ActiveAttacks      []DDoSEvent
	RecentEvents       []StatusEvent
	// LiveAssets are the servers and VMs that have a live sample.
	LiveAssets []apitypes.AssetRef
}

type kindStatusCount struct {
	Kind, Status string
	N            int
}

const (
	ovAssetCountsSQL = `
		SELECT kind, status, count(*)::int,
		       COALESCE(sum(bandwidth_capacity_mbps) FILTER (WHERE kind = 'server'), 0)::bigint
		FROM assets GROUP BY kind, status`

	// Longest first: the oldest status change is the longest outage.
	ovProblemsSQL = `
		SELECT a.id, a.kind, a.name, a.status, a.status_reason, a.status_changed_at, p.name, l.name
		FROM assets a
		LEFT JOIN assets p ON p.id = a.parent_id
		LEFT JOIN locations l ON l.id = a.location_id
		WHERE a.status IN ('down', 'degraded')
		ORDER BY a.status_changed_at ASC NULLS LAST, lower(a.name), a.id
		LIMIT $1`

	ovMonitorsSQL = `
		SELECT count(*)::int, (count(*) FILTER (WHERE status = 'up'))::int,
		       (count(*) FILTER (WHERE status = 'down'))::int
		FROM monitors`

	// Top-level IPv4 subnets only (nested subnets would count the same
	// addresses twice), each with the number of usable addresses it has
	// consumed: the rows inside its usable range plus its gateway when that
	// is not recorded. It is the /ipam/summary rule (ipam/usage.go), so the
	// dashboard and the IPAM page agree; network/broadcast are excluded
	// below /31 only.
	ovV4SubnetsSQL = `
SELECT masklen(s.cidr),
       rng.size,
       CASE WHEN rng.size IS NOT NULL THEN
           -- Range-aware: only the owned ranges count, as on the IPAM page.
           (SELECT count(*) FROM ip_subnet_ranges r
             JOIN ip_addresses a ON a.address >= r.first AND a.address <= r.last
            WHERE r.subnet_id = s.id)
         + CASE WHEN s.gateway IS NOT NULL
                     AND NOT EXISTS (SELECT 1 FROM ip_addresses g WHERE g.address = s.gateway)
                     AND EXISTS (SELECT 1 FROM ip_subnet_ranges r
                                  WHERE r.subnet_id = s.id
                                    AND s.gateway >= r.first AND s.gateway <= r.last)
                THEN 1 ELSE 0 END
       ELSE
           (SELECT count(*) FROM ip_addresses a
             WHERE a.address <<= s.cidr
               AND (masklen(s.cidr) >= 31
                    OR (a.address <> set_masklen(s.cidr::inet, 32)
                        AND a.address <> set_masklen(broadcast(s.cidr), 32))))
         + CASE WHEN s.gateway IS NOT NULL AND s.gateway <<= s.cidr
                     AND (masklen(s.cidr) >= 31
                          OR (s.gateway <> set_masklen(s.cidr::inet, 32)
                              AND s.gateway <> set_masklen(broadcast(s.cidr), 32)))
                     AND NOT EXISTS (SELECT 1 FROM ip_addresses g WHERE g.address = s.gateway)
                THEN 1 ELSE 0 END
       END AS consumed
  FROM ip_subnets s
  LEFT JOIN LATERAL (
       -- NULL when the subnet owns no range: the Go side falls back to the
       -- usable host size of the prefix.
       SELECT sum((split_part(host(r.last),'.',1)::bigint << 24)
                         + (split_part(host(r.last),'.',2)::bigint << 16)
                         + (split_part(host(r.last),'.',3)::bigint << 8)
                         +  split_part(host(r.last),'.',4)::bigint
                         - (split_part(host(r.first),'.',1)::bigint << 24)
                         - (split_part(host(r.first),'.',2)::bigint << 16)
                         - (split_part(host(r.first),'.',3)::bigint << 8)
                         -  split_part(host(r.first),'.',4)::bigint
                         + 1) AS size
         FROM ip_subnet_ranges r WHERE r.subnet_id = s.id) rng ON true
 WHERE family(s.cidr) = 4
   AND NOT EXISTS (SELECT 1 FROM ip_subnets p WHERE p.cidr >> s.cidr)`

	ovSubnetCountSQL = `SELECT count(*)::int FROM ip_subnets`

	ovStorageSQL = `
		SELECT COALESCE(sum(total_bytes), 0)::bigint, COALESCE(sum(used_bytes), 0)::bigint,
		       (SELECT COALESCE(sum(size_bytes), 0) FROM storage_allocations)::bigint
		FROM storage_pools`

	ovBackupSQL = `
		SELECT COALESCE(sum(total_bytes), 0)::bigint, COALESCE(sum(used_bytes), 0)::bigint, count(*)::int,
		       (SELECT count(*) FROM backup_jobs WHERE last_status = 'failed')::int
		FROM backup_targets`

	ovDDoSCountsSQL = `
		SELECT (SELECT count(*) FROM ddos_events WHERE status = 'active')::int,
		       (SELECT count(*) FROM ddos_events WHERE started_at >= now() - interval '24 hours')::int`

	// abbrev() prints host addresses without their /32 or /128 suffix.
	ovActiveAttacksSQL = `
		SELECT e.id, i.id, i.name, i.type, e.external_id, abbrev(e.ip),
		       a.id, a.kind, a.name, a.status,
		       e.status, e.vector, e.peak_bps, e.peak_pps, e.started_at, e.ended_at,
		       floor(GREATEST(0, EXTRACT(EPOCH FROM (COALESCE(e.ended_at, now()) - e.started_at))))::bigint,
		       e.details
		FROM ddos_events e
		JOIN integrations i ON i.id = e.integration_id
		LEFT JOIN assets a ON a.id = e.asset_id
		WHERE e.status = 'active'
		ORDER BY e.started_at DESC, e.id
		LIMIT $1`

	ovRecentEventsSQL = `
		SELECT e.id, e.from_status, e.to_status, e.reason, e.occurred_at,
		       a.id, a.kind, a.name, a.status, m.id, m.name
		FROM status_events e
		LEFT JOIN assets a ON a.id = e.asset_id
		LEFT JOIN monitors m ON m.id = e.monitor_id
		ORDER BY e.occurred_at DESC, e.id DESC
		LIMIT $1`

	ovLiveAssetsSQL = `
		SELECT id, kind, name, status FROM assets
		WHERE kind IN ('server', 'vm') AND id = ANY($1::uuid[])`
)

// ovAgentsSQL counts active agents; revoked agents never report again so they
// are neither online nor offline.
var ovAgentsSQL = `
	SELECT count(*)::int, (count(*) FILTER (WHERE ` + db.AgentOnlineSQL("ag") + `))::int
	FROM agents ag WHERE ag.status = 'active'`

// loadOverviewRows runs every overview query in a single batch: one network
// round trip, each statement served by an index or a small aggregate.
// liveIDs are the asset ids present in the live cache.
func loadOverviewRows(ctx context.Context, q db.Querier, liveIDs []string) (overviewRows, error) {
	var out overviewRows
	b := &pgx.Batch{}
	b.Queue(ovAssetCountsSQL).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var c kindStatusCount
			var capacity int64
			if err := rows.Scan(&c.Kind, &c.Status, &c.N, &capacity); err != nil {
				return err
			}
			out.Counts = append(out.Counts, c)
			out.ServerCapacityMbps += capacity
		}
		return rows.Err()
	})
	b.Queue(ovProblemsSQL, overviewMaxProblems).Query(func(rows pgx.Rows) error {
		var err error
		out.Problems, err = pgx.CollectRows(rows, scanProblem)
		return err
	})
	b.Queue(ovAgentsSQL).QueryRow(func(row pgx.Row) error {
		return row.Scan(&out.Agents.Total, &out.Agents.Online)
	})
	b.Queue(ovMonitorsSQL).QueryRow(func(row pgx.Row) error {
		return row.Scan(&out.Monitors.Total, &out.Monitors.Up, &out.Monitors.Down)
	})
	b.Queue(ovV4SubnetsSQL).Query(func(rows pgx.Rows) error {
		var err error
		out.V4Subnets, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (v4SubnetUse, error) {
			var u v4SubnetUse
			var plen int
			var ranges *int64
			if err := r.Scan(&plen, &ranges, &u.Consumed); err != nil {
				return u, err
			}
			u.Usable = ipv4UsableSize(plen)
			if ranges != nil {
				u.Usable = *ranges
			}
			return u, err
		})
		return err
	})
	b.Queue(ovSubnetCountSQL).QueryRow(func(row pgx.Row) error {
		return row.Scan(&out.Subnets)
	})
	b.Queue(ovStorageSQL).QueryRow(func(row pgx.Row) error {
		return row.Scan(&out.Storage.TotalBytes, &out.Storage.UsedBytes, &out.Storage.AllocatedBytes)
	})
	b.Queue(ovBackupSQL).QueryRow(func(row pgx.Row) error {
		return row.Scan(&out.Backup.TotalBytes, &out.Backup.UsedBytes, &out.Backup.Targets, &out.Backup.FailedJobs)
	})
	b.Queue(ovDDoSCountsSQL).QueryRow(func(row pgx.Row) error {
		return row.Scan(&out.DDoSActive, &out.DDoSLast24h)
	})
	b.Queue(ovActiveAttacksSQL, overviewMaxActiveAttack).Query(func(rows pgx.Rows) error {
		var err error
		out.ActiveAttacks, err = pgx.CollectRows(rows, scanDDoSEvent)
		return err
	})
	b.Queue(ovRecentEventsSQL, overviewRecentEvents).Query(func(rows pgx.Rows) error {
		var err error
		out.RecentEvents, err = pgx.CollectRows(rows, scanStatusEvent)
		return err
	})
	b.Queue(ovLiveAssetsSQL, liveIDs).Query(func(rows pgx.Rows) error {
		var err error
		out.LiveAssets, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (apitypes.AssetRef, error) {
			var a apitypes.AssetRef
			err := r.Scan(&a.ID, &a.Kind, &a.Name, &a.Status)
			return a, err
		})
		return err
	})
	if err := q.SendBatch(ctx, b).Close(); err != nil {
		return overviewRows{}, err
	}
	return out, nil
}

func scanProblem(r pgx.CollectableRow) (OverviewProblem, error) {
	var p OverviewProblem
	err := r.Scan(&p.ID, &p.Kind, &p.Name, &p.Status, &p.StatusReason, &p.StatusChangedAt,
		&p.ParentName, &p.LocationName)
	p.StatusChangedAt = utcPtr(p.StatusChangedAt)
	return p, err
}

// assetRefOf builds an optional AssetRef from LEFT JOINed columns.
func assetRefOf(id, kind, name, status *string) *apitypes.AssetRef {
	if id == nil {
		return nil
	}
	return &apitypes.AssetRef{ID: *id, Kind: deref(kind), Name: deref(name), Status: deref(status)}
}

func scanDDoSEvent(r pgx.CollectableRow) (DDoSEvent, error) {
	var (
		e                                    DDoSEvent
		assetID, assetKind, assetName, aStat *string
		details                              []byte
	)
	err := r.Scan(&e.ID, &e.Integration.ID, &e.Integration.Name, &e.Integration.Type, &e.ExternalID, &e.IP,
		&assetID, &assetKind, &assetName, &aStat,
		&e.Status, &e.Vector, &e.PeakBps, &e.PeakPps, &e.StartedAt, &e.EndedAt, &e.DurationSeconds, &details)
	if err != nil {
		return DDoSEvent{}, err
	}
	e.Asset = assetRefOf(assetID, assetKind, assetName, aStat)
	e.StartedAt, e.EndedAt = e.StartedAt.UTC(), utcPtr(e.EndedAt)
	e.Details = details
	if len(e.Details) == 0 {
		e.Details = []byte("{}")
	}
	return e, nil
}

func scanStatusEvent(r pgx.CollectableRow) (StatusEvent, error) {
	var (
		e                                    StatusEvent
		assetID, assetKind, assetName, aStat *string
		monitorID, monitorName               *string
		occurred                             time.Time
	)
	err := r.Scan(&e.ID, &e.FromStatus, &e.ToStatus, &e.Reason, &occurred,
		&assetID, &assetKind, &assetName, &aStat, &monitorID, &monitorName)
	if err != nil {
		return StatusEvent{}, err
	}
	e.OccurredAt = occurred.UTC()
	e.Asset = assetRefOf(assetID, assetKind, assetName, aStat)
	if monitorID != nil {
		e.Monitor = &apitypes.NamedRef{ID: *monitorID, Name: deref(monitorName)}
	}
	return e, nil
}
