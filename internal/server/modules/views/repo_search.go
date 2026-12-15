package views

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/db"
)

// Every search query takes $1 = lower-cased term, $2 = prefix pattern,
// $3 = contains pattern, $4 = limit, and returns its best matches first.
// Inventories are small enough (thousands of rows) for these LIKE scans.
const (
	searchAssetsSQL = `
		SELECT a.id, a.kind, a.name, a.hostname, a.status,
		       CASE WHEN lower(a.name) = $1 OR lower(a.hostname) = $1 OR $1 = ANY(a.tags) THEN 0
		            WHEN lower(a.name) LIKE $2 OR lower(a.hostname) LIKE $2
		              OR EXISTS (SELECT 1 FROM unnest(a.tags) t WHERE t LIKE $2) THEN 1
		            ELSE 2 END AS rank
		FROM assets a
		WHERE lower(a.name) LIKE $3 OR lower(a.hostname) LIKE $3
		   OR EXISTS (SELECT 1 FROM unnest(a.tags) t WHERE t LIKE $3)
		ORDER BY rank, lower(a.name), a.id
		LIMIT $4`

	searchLocationsSQL = `
		SELECT id, name, kind, city, country_code,
		       CASE WHEN lower(name) = $1 THEN 0 WHEN lower(name) LIKE $2 THEN 1 ELSE 2 END AS rank
		FROM locations
		WHERE lower(name) LIKE $3 OR lower(city) LIKE $3
		ORDER BY rank, lower(name), id
		LIMIT $4`

	searchSubnetsSQL = `
		SELECT id, text(cidr), name,
		       CASE WHEN text(cidr) = $1 OR host(cidr) = $1 OR lower(name) = $1 THEN 0
		            WHEN text(cidr) LIKE $2 OR lower(name) LIKE $2 THEN 1
		            ELSE 2 END AS rank
		FROM ip_subnets
		WHERE text(cidr) LIKE $3 OR lower(name) LIKE $3
		ORDER BY rank, cidr, id
		LIMIT $4`

	// Addresses match on a textual prefix only ("10.0.1" finds 10.0.1.x).
	searchIPsSQL = `
		SELECT ip.id, host(ip.address), ip.status, ip.dns_name, ip.asset_id, a.name, ip.subnet_id, text(s.cidr),
		       CASE WHEN host(ip.address) = $1 THEN 0 ELSE 1 END AS rank
		FROM ip_addresses ip
		LEFT JOIN assets a ON a.id = ip.asset_id
		LEFT JOIN ip_subnets s ON s.id = ip.subnet_id
		WHERE host(ip.address) LIKE $2
		ORDER BY rank, ip.address, ip.id
		LIMIT $3`

	searchBackupTargetsSQL = `
		SELECT id, name, type, provider,
		       CASE WHEN lower(name) = $1 THEN 0 WHEN lower(name) LIKE $2 THEN 1 ELSE 2 END AS rank
		FROM backup_targets
		WHERE lower(name) LIKE $3 OR lower(provider) LIKE $3 OR lower(endpoint) LIKE $3
		ORDER BY rank, lower(name), id
		LIMIT $4`

	searchMonitorsSQL = `
		SELECT id, name, type, target, status,
		       CASE WHEN lower(name) = $1 OR lower(target) = $1 THEN 0
		            WHEN lower(name) LIKE $2 OR lower(target) LIKE $2 THEN 1
		            ELSE 2 END AS rank
		FROM monitors
		WHERE lower(name) LIKE $3 OR lower(target) LIKE $3
		ORDER BY rank, lower(name), id
		LIMIT $4`
)

// loadSearchHits queries every category of q.Scope in a single batch.
func loadSearchHits(ctx context.Context, q db.Querier, sq searchQuery) ([]searchHit, error) {
	var hits []searchHit
	b := &pgx.Batch{}
	collect := func(scan func(pgx.CollectableRow) (searchHit, error)) func(pgx.Rows) error {
		return func(rows pgx.Rows) error {
			found, err := pgx.CollectRows(rows, scan)
			hits = append(hits, found...)
			return err
		}
	}
	args := []any{sq.Term, sq.Prefix, sq.Contains, sq.Limit}
	if sq.Scope.Assets {
		b.Queue(searchAssetsSQL, args...).Query(collect(scanAssetHit))
		b.Queue(searchLocationsSQL, args...).Query(collect(scanLocationHit))
	}
	if sq.Scope.IPAM {
		b.Queue(searchSubnetsSQL, args...).Query(collect(scanSubnetHit))
		if looksLikeIPPrefix(sq.Term) {
			canLink := sq.Scope.Assets
			b.Queue(searchIPsSQL, sq.Term, sq.Prefix, sq.Limit).Query(collect(func(r pgx.CollectableRow) (searchHit, error) {
				return scanIPHit(r, canLink)
			}))
		}
	}
	if sq.Scope.BackupTargets {
		b.Queue(searchBackupTargetsSQL, args...).Query(collect(scanBackupTargetHit))
	}
	if sq.Scope.Monitors {
		b.Queue(searchMonitorsSQL, args...).Query(collect(scanMonitorHit))
	}
	if b.Len() == 0 {
		return nil, nil
	}
	if err := q.SendBatch(ctx, b).Close(); err != nil {
		return nil, err
	}
	return hits, nil
}

func scanAssetHit(r pgx.CollectableRow) (searchHit, error) {
	var h searchHit
	var kind, hostname, status string
	if err := r.Scan(&h.Result.ID, &kind, &h.Result.Label, &hostname, &status, &h.Rank); err != nil {
		return h, err
	}
	h.Result.Type, h.Result.Sublabel = resultAsset, joinNonEmpty(" · ", kind, hostname)
	h.Result.Status, h.Result.URL = &status, assetURL(h.Result.ID)
	return h, nil
}

func scanLocationHit(r pgx.CollectableRow) (searchHit, error) {
	var h searchHit
	var kind, city, country string
	if err := r.Scan(&h.Result.ID, &h.Result.Label, &kind, &city, &country, &h.Rank); err != nil {
		return h, err
	}
	h.Result.Type, h.Result.URL = resultLocation, "/locations"
	h.Result.Sublabel = joinNonEmpty(" · ", kind, joinNonEmpty(", ", city, country))
	return h, nil
}

func scanSubnetHit(r pgx.CollectableRow) (searchHit, error) {
	var h searchHit
	if err := r.Scan(&h.Result.ID, &h.Result.Label, &h.Result.Sublabel, &h.Rank); err != nil {
		return h, err
	}
	h.Result.Type, h.Result.URL = resultSubnet, subnetURL(h.Result.ID)
	return h, nil
}

func scanIPHit(r pgx.CollectableRow, canLinkAssets bool) (searchHit, error) {
	var (
		h                    searchHit
		status, dnsName      string
		assetID, assetName   *string
		subnetID, subnetCIDR *string
	)
	if err := r.Scan(&h.Result.ID, &h.Result.Label, &status, &dnsName, &assetID, &assetName,
		&subnetID, &subnetCIDR, &h.Rank); err != nil {
		return h, err
	}
	h.Result.Type, h.Result.Status = resultIP, &status
	h.Result.Sublabel = joinNonEmpty(" · ", deref(assetName), dnsName)
	if h.Result.Sublabel == "" {
		h.Result.Sublabel = deref(subnetCIDR)
	}
	h.Result.URL = ipURL(assetID, subnetID, canLinkAssets)
	return h, nil
}

func scanBackupTargetHit(r pgx.CollectableRow) (searchHit, error) {
	var h searchHit
	var typ, provider string
	if err := r.Scan(&h.Result.ID, &h.Result.Label, &typ, &provider, &h.Rank); err != nil {
		return h, err
	}
	h.Result.Type, h.Result.URL = resultBackupTarget, "/backups"
	h.Result.Sublabel = joinNonEmpty(" · ", typ, provider)
	return h, nil
}

func scanMonitorHit(r pgx.CollectableRow) (searchHit, error) {
	var h searchHit
	var typ, target, status string
	if err := r.Scan(&h.Result.ID, &h.Result.Label, &typ, &target, &status, &h.Rank); err != nil {
		return h, err
	}
	h.Result.Type, h.Result.URL = resultMonitor, "/monitoring/"+h.Result.ID
	h.Result.Sublabel, h.Result.Status = joinNonEmpty(" · ", typ, target), &status
	return h, nil
}
