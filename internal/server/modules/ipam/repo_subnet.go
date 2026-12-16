package ipam

import (
	"context"
	"fmt"
	"net/netip"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/internal/server/apitypes"
	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// hostMaskLen is the full prefix length of the family of the subnet s.
const hostMaskLen = `CASE family(s.cidr) WHEN 4 THEN 32 ELSE 128 END`

// usageLateral computes, for the subnet aliased s, the recorded rows by
// status (by containment, so nested subnets count towards their parents) and
// whether the network, broadcast and gateway addresses are recorded. The
// btree index on ip_addresses.address serves the <<= range scan.
const usageLateral = `
	CROSS JOIN LATERAL (
		SELECT count(*) FILTER (WHERE a.status = 'assigned')::int   AS assigned,
		       count(*) FILTER (WHERE a.status = 'reserved')::int   AS reserved,
		       count(*) FILTER (WHERE a.status = 'dhcp')::int       AS dhcp,
		       count(*) FILTER (WHERE a.status = 'deprecated')::int AS deprecated,
		       COALESCE(bool_or(a.address = set_masklen(s.cidr::inet, ` + hostMaskLen + `)), false)    AS net_rec,
		       COALESCE(bool_or(a.address = set_masklen(broadcast(s.cidr), ` + hostMaskLen + `)), false) AS bcast_rec,
		       COALESCE(bool_or(a.address = s.gateway), false) AS gw_rec
		  FROM ip_addresses a
		 WHERE a.address <<= s.cidr) u`

// subnetQuery returns the full subnet SELECT over the given row source, which
// must expose ip_subnets columns under the alias s.
func subnetQuery(from string) string {
	return `
	SELECT s.id, s.cidr::text, s.name, s.description,
	       l.id, l.name,
	       ra.id, ra.kind, ra.name, ra.status,
	       s.vlan_id, host(s.gateway), s.dns_servers::text[], s.is_public, s.tags,
	       (SELECT p.id FROM ip_subnets p WHERE p.cidr >> s.cidr ORDER BY masklen(p.cidr) DESC LIMIT 1),
	       u.assigned, u.reserved, u.dhcp, u.deprecated, u.net_rec, u.bcast_rec, u.gw_rec,
	       s.created_at, s.updated_at
	  FROM ` + from + `
	  LEFT JOIN locations l ON l.id = s.location_id
	  LEFT JOIN assets ra ON ra.id = s.routed_to_asset_id` + usageLateral
}

// subnetScan is one scanned subnet with the facts attachRanges needs to
// recompute its usage against the owned ranges.
type subnetScan struct {
	sub        Subnet
	usage      usageResult // usage over the whole usable range
	gateway    *netip.Addr
	gwRecorded bool
}

// scanSubnet reads one subnet row with its base usage (computed over the
// whole usable range, before the owned ranges restrict it).
func scanSubnet(row pgx.Row) (subnetScan, error) {
	var (
		x                              Subnet
		locID, locName                 *string
		raID, raKind, raName, raStatus *string
		gateway                        *string
		dns                            []string
		c                              usageCounts
	)
	err := row.Scan(&x.ID, &x.CIDR, &x.Name, &x.Description,
		&locID, &locName, &raID, &raKind, &raName, &raStatus,
		&x.VLANID, &gateway, &dns, &x.IsPublic, &x.Tags, &x.ParentSubnetID,
		&c.Assigned, &c.Reserved, &c.DHCP, &c.Deprecated, &c.NetworkRecorded, &c.BroadcastRecorded, &c.GatewayRecorded,
		&x.CreatedAt, &x.UpdatedAt)
	if err != nil {
		return subnetScan{}, err
	}
	p, err := parsePrefix(x.CIDR)
	if err != nil {
		return subnetScan{}, fmt.Errorf("ipam: stored cidr %q: %w", x.CIDR, err)
	}
	x.CIDR, x.Version = p.String(), ipVersion(p.Addr())
	if locID != nil {
		x.Location = &apitypes.NamedRef{ID: *locID, Name: deref(locName)}
	}
	if raID != nil {
		x.RoutedTo = &apitypes.AssetRef{ID: *raID, Kind: deref(raKind), Name: deref(raName), Status: deref(raStatus)}
	}
	var gw *netip.Addr
	if gateway != nil {
		if a, err := parseAddr(*gateway); err == nil {
			gw = &a
			s := a.String()
			x.Gateway = &s
		}
	}
	x.DNSServers = make([]string, 0, len(dns))
	for _, d := range dns {
		x.DNSServers = append(x.DNSServers, formatAddrText(d))
	}
	if x.Tags == nil {
		x.Tags = []string{}
	}
	x.Ranges = []SubnetRange{}
	u := computeUsage(p, gw, c)
	x.Usage = u.toAPI()
	x.CreatedAt, x.UpdatedAt = x.CreatedAt.UTC(), x.UpdatedAt.UTC()
	return subnetScan{sub: x, usage: u, gateway: gw, gwRecorded: c.GatewayRecorded}, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// subnetFilter holds the GET /ipam/subnets filters.
type subnetFilter struct {
	Q          string
	LocationID string
	Version    int
	IsPublic   *bool
}

// conditions renders the filter as SQL conditions on the alias s.
func (f subnetFilter) conditions(a *sqlArgs) []string {
	conds := []string{}
	if f.Q != "" {
		like := a.add("%" + escapeLike(f.Q) + "%")
		or := []string{
			"s.name ILIKE " + like,
			"s.description ILIKE " + like,
			"s.cidr::text ILIKE " + a.add(escapeLike(f.Q)+"%"),
			a.add(strings.ToLower(f.Q)) + " = ANY(s.tags)",
		}
		// An address finds the subnets containing it, a prefix the subnets inside it.
		if ip, err := parseAddr(f.Q); err == nil {
			or = append(or, "s.cidr >>= "+a.add(ip.String())+"::text::inet")
		} else if p, err := parsePrefix(f.Q); err == nil {
			or = append(or, "s.cidr <<= "+a.add(p.String())+"::text::cidr")
		}
		conds = append(conds, "("+strings.Join(or, " OR ")+")")
	}
	if f.LocationID != "" {
		conds = append(conds, "s.location_id = "+a.add(f.LocationID))
	}
	if f.Version != 0 {
		conds = append(conds, "family(s.cidr) = "+a.add(f.Version))
	}
	if f.IsPublic != nil {
		conds = append(conds, "s.is_public = "+a.add(*f.IsPublic))
	}
	return conds
}

// listSubnets returns a page of subnets sorted by cidr (parents before their
// children). Usage is only computed for the rows of the page.
func listSubnets(ctx context.Context, q db.Querier, f subnetFilter, p httpx.Page) ([]Subnet, int, error) {
	a := &sqlArgs{}
	where := whereClause(f.conditions(a))
	var total int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM ip_subnets s`+where, a.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	page := `(SELECT * FROM ip_subnets s` + where + ` ORDER BY s.cidr LIMIT ` + a.add(p.Limit) +
		` OFFSET ` + a.add(p.Offset) + `) s`
	rows, err := q.Query(ctx, subnetQuery(page)+` ORDER BY s.cidr`, a.args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	scans := []subnetScan{}
	for rows.Next() {
		x, err := scanSubnet(rows)
		if err != nil {
			return nil, 0, err
		}
		scans = append(scans, x)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := attachRanges(ctx, q, scans); err != nil {
		return nil, 0, err
	}
	out := make([]Subnet, len(scans))
	for i := range scans {
		out[i] = scans[i].sub
	}
	return out, total, nil
}

// getSubnet loads one subnet with its usage.
func getSubnet(ctx context.Context, q db.Querier, id string) (Subnet, error) {
	s, err := scanSubnet(q.QueryRow(ctx, subnetQuery(`ip_subnets s`)+` WHERE s.id = $1`, id))
	if db.IsNoRows(err) {
		return Subnet{}, errSubnetNotFound()
	}
	if err != nil {
		return Subnet{}, err
	}
	one := []subnetScan{s}
	if err := attachRanges(ctx, q, one); err != nil {
		return Subnet{}, err
	}
	return one[0].sub, nil
}

// attachRanges loads the owned ranges of every scanned subnet and, when a
// subnet owns some, recomputes its usage against them (usable and free count
// only the addresses inside the ranges; the rest is "not ours"). The ranges
// are also embedded in the API response.
func attachRanges(ctx context.Context, q db.Querier, scans []subnetScan) error {
	subs := make([]Subnet, len(scans))
	for i := range scans {
		subs[i] = scans[i].sub
	}
	if err := rangesOfSubnets(ctx, q, subs); err != nil {
		return err
	}
	owned := make([]string, 0, len(scans))
	for i := range scans {
		scans[i].sub.Ranges = subs[i].Ranges
		if len(subs[i].Ranges) > 0 {
			owned = append(owned, subs[i].ID)
		}
	}
	if len(owned) == 0 {
		return nil
	}
	inRange, err := recordedInRangeSubnets(ctx, q, owned)
	if err != nil {
		return err
	}
	for i := range scans {
		rs := scans[i].sub.Ranges
		if len(rs) == 0 {
			continue
		}
		counts := inRange[scans[i].sub.ID]
		scans[i].sub.Usage = scans[i].usage.
			withRanges(rangesHost(rs), scans[i].gateway, counts, scans[i].gwRecorded).toAPI()
	}
	return nil
}

// Row lock strengths for lockSubnet.
//
// Allocations and edits take FOR NO KEY UPDATE: it serialises them with each
// other exactly like FOR UPDATE, but does not conflict with the FOR KEY SHARE
// lock taken by the foreign-key check of a concurrent address insert. With
// plain FOR UPDATE, an allocation waiting on an uncommitted manual insert of
// the same address while that insert waits on the subnet row deadlocks.
// Deletion removes the key, so it takes FOR UPDATE.
type subnetLock string

const (
	lockForWrite  subnetLock = "FOR NO KEY UPDATE"
	lockForDelete subnetLock = "FOR UPDATE"
)

// lockSubnet loads the stored editable values of a subnet and locks its row
// for the rest of the transaction.
func lockSubnet(ctx context.Context, q db.Querier, id string, mode subnetLock) (subnetFields, error) {
	var (
		f       subnetFields
		gateway *string
		dns     []string
	)
	// mode is one of the two constants above, never user input.
	err := q.QueryRow(ctx, `
		SELECT cidr::text, name, description, location_id, routed_to_asset_id, vlan_id,
		       host(gateway), dns_servers::text[], is_public, tags
		  FROM ip_subnets WHERE id = $1 `+string(mode), id).
		Scan(&f.CIDR, &f.Name, &f.Description, &f.LocationID, &f.RoutedToAssetID, &f.VLANID,
			&gateway, &dns, &f.IsPublic, &f.Tags)
	if db.IsNoRows(err) {
		return subnetFields{}, errSubnetNotFound()
	}
	if err != nil {
		return subnetFields{}, err
	}
	if gateway != nil {
		g := formatAddrText(*gateway)
		f.Gateway = &g
	}
	f.DNSServers = make([]string, 0, len(dns))
	for _, d := range dns {
		f.DNSServers = append(f.DNSServers, formatAddrText(d))
	}
	if f.Tags == nil {
		f.Tags = []string{}
	}
	return f, nil
}

func insertSubnet(ctx context.Context, q db.Querier, f subnetFields) (string, error) {
	var id string
	err := q.QueryRow(ctx, `
		INSERT INTO ip_subnets (cidr, name, description, location_id, routed_to_asset_id, vlan_id,
		                        gateway, dns_servers, is_public, tags)
		VALUES ($1::text::cidr, $2, $3, $4, $5, $6, $7::text::inet, $8::text[]::inet[], $9, $10)
		RETURNING id`,
		f.CIDR, f.Name, f.Description, f.LocationID, f.RoutedToAssetID, f.VLANID,
		f.Gateway, f.DNSServers, f.IsPublic, f.Tags).Scan(&id)
	return id, err
}

func updateSubnet(ctx context.Context, q db.Querier, id string, f subnetFields) error {
	_, err := q.Exec(ctx, `
		UPDATE ip_subnets
		   SET name = $2, description = $3, location_id = $4, routed_to_asset_id = $5, vlan_id = $6,
		       gateway = $7::text::inet, dns_servers = $8::text[]::inet[], is_public = $9, tags = $10, updated_at = now()
		 WHERE id = $1`,
		id, f.Name, f.Description, f.LocationID, f.RoutedToAssetID, f.VLANID,
		f.Gateway, f.DNSServers, f.IsPublic, f.Tags)
	return err
}

// relinkIntoSubnet points the addresses inside a newly created subnet to it
// when they were unlinked or linked to a less specific (containing) subnet.
func relinkIntoSubnet(ctx context.Context, q db.Querier, id, cidr string) (int64, error) {
	tag, err := q.Exec(ctx, `
		UPDATE ip_addresses a SET subnet_id = $1, updated_at = now()
		 WHERE a.address <<= $2::text::cidr
		   AND (a.subnet_id IS NULL OR EXISTS (
		        SELECT 1 FROM ip_subnets p
		         WHERE p.id = a.subnet_id AND masklen(p.cidr) < masklen($2::text::cidr)))`, id, cidr)
	return tag.RowsAffected(), err
}

// relinkOutOfSubnet hands the addresses of a subnet about to be deleted to
// the next most specific subnet containing them; addresses left without any
// containing subnet stay linked and are removed by the cascade.
func relinkOutOfSubnet(ctx context.Context, q db.Querier, id string) (int64, error) {
	tag, err := q.Exec(ctx, `
		UPDATE ip_addresses a
		   SET subnet_id = (SELECT p.id FROM ip_subnets p
		                     WHERE p.id <> $1 AND p.cidr >>= a.address
		                     ORDER BY masklen(p.cidr) DESC LIMIT 1),
		       updated_at = now()
		 WHERE a.subnet_id = $1
		   AND EXISTS (SELECT 1 FROM ip_subnets p WHERE p.id <> $1 AND p.cidr >>= a.address)`, id)
	return tag.RowsAffected(), err
}

// deleteSubnet deletes the subnet and returns the number of addresses removed
// by the cascade.
func deleteSubnet(ctx context.Context, q db.Querier, id string) (int64, error) {
	var n int64
	if err := q.QueryRow(ctx, `SELECT count(*) FROM ip_addresses WHERE subnet_id = $1`, id).Scan(&n); err != nil {
		return 0, err
	}
	tag, err := q.Exec(ctx, `DELETE FROM ip_subnets WHERE id = $1`, id)
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() == 0 {
		return 0, errSubnetNotFound()
	}
	return n, nil
}

// locationExists reports whether the location exists.
func locationExists(ctx context.Context, q db.Querier, id string) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM locations WHERE id = $1)`, id).Scan(&ok)
	return ok, err
}

// lockAssetKey reports whether the asset exists and, when it does, holds a
// KEY SHARE lock so it cannot be deleted before the transaction ends.
func lockAssetKey(ctx context.Context, q db.Querier, id string) (bool, error) {
	var found string
	err := q.QueryRow(ctx, `SELECT id FROM assets WHERE id = $1 FOR KEY SHARE`, id).Scan(&found)
	if db.IsNoRows(err) {
		return false, nil
	}
	return err == nil, err
}
