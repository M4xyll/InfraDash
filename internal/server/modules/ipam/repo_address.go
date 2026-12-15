package ipam

import (
	"context"
	"net/netip"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/apitypes"
	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

const addressSelect = `
	SELECT a.id, host(a.address), family(a.address), a.status,
	       s.id, s.cidr::text, s.name,
	       x.id, x.kind, x.name, x.status,
	       a.interface_name, a.is_primary, a.dns_name, a.mac, a.description,
	       a.reserved_until, a.source, a.created_at, a.updated_at
	  FROM ip_addresses a
	  LEFT JOIN ip_subnets s ON s.id = a.subnet_id
	  LEFT JOIN assets x ON x.id = a.asset_id`

func scanAddress(row pgx.Row) (IPAddress, error) {
	var (
		x                                IPAddress
		subID, subCIDR, subName          *string
		assetID, kind, name, assetStatus *string
	)
	err := row.Scan(&x.ID, &x.Address, &x.Version, &x.Status,
		&subID, &subCIDR, &subName,
		&assetID, &kind, &name, &assetStatus,
		&x.InterfaceName, &x.IsPrimary, &x.DNSName, &x.MAC, &x.Description,
		&x.ReservedUntil, &x.Source, &x.CreatedAt, &x.UpdatedAt)
	if err != nil {
		return IPAddress{}, err
	}
	x.Address = formatAddrText(x.Address)
	if subID != nil {
		cidr := deref(subCIDR)
		if p, err := parsePrefix(cidr); err == nil {
			cidr = p.String()
		}
		x.Subnet = &SubnetRef{ID: *subID, CIDR: cidr, Name: deref(subName)}
	}
	if assetID != nil {
		x.Asset = &apitypes.AssetRef{ID: *assetID, Kind: deref(kind), Name: deref(name), Status: deref(assetStatus)}
	}
	x.ReservedUntil = utcPtr(x.ReservedUntil)
	x.CreatedAt, x.UpdatedAt = x.CreatedAt.UTC(), x.UpdatedAt.UTC()
	return x, nil
}

func collectAddresses(rows pgx.Rows) ([]IPAddress, error) {
	defer rows.Close()
	out := []IPAddress{}
	for rows.Next() {
		x, err := scanAddress(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// addressFilter holds the GET /ipam/addresses filters.
type addressFilter struct {
	Q        string
	Status   string
	AssetID  string
	SubnetID string
	Version  int
	Source   string
}

// conditions renders the filter as SQL conditions on the aliases a
// (ip_addresses) and x (assets).
func (f addressFilter) conditions(a *sqlArgs) []string {
	conds := []string{}
	if f.Q != "" {
		like := a.add("%" + escapeLike(f.Q) + "%")
		conds = append(conds, "(host(a.address) ILIKE "+a.add(escapeLike(f.Q)+"%")+
			" OR a.dns_name ILIKE "+like+" OR a.description ILIKE "+like+
			" OR a.mac ILIKE "+like+" OR x.name ILIKE "+like+")")
	}
	if f.Status != "" {
		conds = append(conds, "a.status = "+a.add(f.Status))
	}
	if f.AssetID != "" {
		conds = append(conds, "a.asset_id = "+a.add(f.AssetID))
	}
	if f.SubnetID != "" {
		conds = append(conds, "a.subnet_id = "+a.add(f.SubnetID))
	}
	if f.Version != 0 {
		conds = append(conds, "family(a.address) = "+a.add(f.Version))
	}
	if f.Source != "" {
		conds = append(conds, "a.source = "+a.add(f.Source))
	}
	return conds
}

// listAddresses returns a page of addresses sorted by address.
func listAddresses(ctx context.Context, q db.Querier, f addressFilter, p httpx.Page) ([]IPAddress, int, error) {
	a := &sqlArgs{}
	where := whereClause(f.conditions(a))
	var total int
	err := q.QueryRow(ctx, `SELECT count(*) FROM ip_addresses a LEFT JOIN assets x ON x.id = a.asset_id`+where,
		a.args...).Scan(&total)
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.Query(ctx, addressSelect+where+` ORDER BY a.address LIMIT `+a.add(p.Limit)+
		` OFFSET `+a.add(p.Offset), a.args...)
	if err != nil {
		return nil, 0, err
	}
	items, err := collectAddresses(rows)
	return items, total, err
}

// getAddress loads one address.
func getAddress(ctx context.Context, q db.Querier, id string) (IPAddress, error) {
	x, err := scanAddress(q.QueryRow(ctx, addressSelect+` WHERE a.id = $1`, id))
	if db.IsNoRows(err) {
		return IPAddress{}, errAddressNotFound()
	}
	return x, err
}

// addressesBetween returns the rows whose address lies in [first, last]
// (same family), sorted by address.
func addressesBetween(ctx context.Context, q db.Querier, first, last netip.Addr) ([]IPAddress, error) {
	rows, err := q.Query(ctx, addressSelect+`
		WHERE a.address >= $1::text::inet AND a.address <= $2::text::inet
		ORDER BY a.address`, first.String(), last.String())
	if err != nil {
		return nil, err
	}
	return collectAddresses(rows)
}

// recordedPageSize bounds each read of the recorded-address walk.
const recordedPageSize = 512

// recordedAddrs streams the recorded addresses of [first, last] in ascending
// order, one page at a time, so a free-address walk only reads the rows that
// precede the free addresses it returns.
func recordedAddrs(ctx context.Context, q db.Querier, first, last netip.Addr) addrSource {
	var (
		page []netip.Addr
		pos  int
		from = first
		done bool
	)
	return func() (netip.Addr, bool, error) {
		if pos == len(page) {
			if done {
				return netip.Addr{}, false, nil
			}
			var err error
			if page, err = recordedPage(ctx, q, from, last); err != nil {
				return netip.Addr{}, false, err
			}
			pos = 0
			if len(page) < recordedPageSize {
				done = true
			} else if from = page[len(page)-1].Next(); !from.IsValid() || last.Less(from) {
				done = true
			}
			if len(page) == 0 {
				return netip.Addr{}, false, nil
			}
		}
		pos++
		return page[pos-1], true, nil
	}
}

func recordedPage(ctx context.Context, q db.Querier, from, last netip.Addr) ([]netip.Addr, error) {
	rows, err := q.Query(ctx, `
		SELECT host(address) FROM ip_addresses
		 WHERE address >= $1::text::inet AND address <= $2::text::inet
		 ORDER BY address LIMIT $3`, from.String(), last.String(), recordedPageSize)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]netip.Addr, 0, recordedPageSize)
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		a, err := parseAddr(formatAddrText(s))
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// lockAddress loads the stored values of an address and locks its row.
func lockAddress(ctx context.Context, q db.Querier, id string) (addressFields, error) {
	var f addressFields
	err := q.QueryRow(ctx, `
		SELECT host(address), family(address), status, asset_id, interface_name, is_primary,
		       dns_name, mac, description, reserved_until, source
		  FROM ip_addresses WHERE id = $1 FOR UPDATE`, id).
		Scan(&f.Address, &f.Version, &f.Status, &f.AssetID, &f.InterfaceName, &f.IsPrimary,
			&f.DNSName, &f.MAC, &f.Description, &f.ReservedUntil, &f.Source)
	if db.IsNoRows(err) {
		return addressFields{}, errAddressNotFound()
	}
	f.Address = formatAddrText(f.Address)
	f.ReservedUntil = utcPtr(f.ReservedUntil)
	return f, err
}

// mostSpecificSubnet returns the id of the smallest subnet containing addr
// (nil when none).
func mostSpecificSubnet(ctx context.Context, q db.Querier, addr string) (*string, error) {
	var id string
	err := q.QueryRow(ctx, `
		SELECT id FROM ip_subnets WHERE cidr >>= $1::text::inet
		 ORDER BY masklen(cidr) DESC LIMIT 1`, addr).Scan(&id)
	if db.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// unsetPrimary clears the primary flag of the other addresses of the asset in
// the given family and returns their ids.
func unsetPrimary(ctx context.Context, q db.Querier, assetID string, version int, exceptID string) ([]string, error) {
	rows, err := q.Query(ctx, `
		UPDATE ip_addresses SET is_primary = false, updated_at = now()
		 WHERE asset_id = $1 AND family(address) = $2 AND is_primary
		   AND ($3 = '' OR id::text <> $3)
		RETURNING id`, assetID, version, exceptID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// insertAddress inserts a row; inserted is false (and no error) when the
// address is already recorded, so allocation can pick another one.
func insertAddress(ctx context.Context, q db.Querier, f addressFields, subnetID *string) (id string, inserted bool, err error) {
	err = q.QueryRow(ctx, `
		INSERT INTO ip_addresses (subnet_id, address, status, asset_id, interface_name, is_primary,
		                          dns_name, mac, description, reserved_until, source)
		VALUES ($1, $2::text::inet, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (address) DO NOTHING
		RETURNING id`,
		subnetID, f.Address, f.Status, f.AssetID, f.InterfaceName, f.IsPrimary,
		f.DNSName, f.MAC, f.Description, f.ReservedUntil, f.Source).Scan(&id)
	if db.IsNoRows(err) {
		return "", false, nil
	}
	return id, err == nil, err
}

func updateAddress(ctx context.Context, q db.Querier, id string, f addressFields, subnetID *string) error {
	_, err := q.Exec(ctx, `
		UPDATE ip_addresses
		   SET subnet_id = $2, address = $3::text::inet, status = $4, asset_id = $5, interface_name = $6,
		       is_primary = $7, dns_name = $8, mac = $9, description = $10, reserved_until = $11,
		       source = $12, updated_at = now()
		 WHERE id = $1`,
		id, subnetID, f.Address, f.Status, f.AssetID, f.InterfaceName, f.IsPrimary,
		f.DNSName, f.MAC, f.Description, f.ReservedUntil, f.Source)
	return err
}

// deleteAddress deletes a row and returns its address and source.
func deleteAddress(ctx context.Context, q db.Querier, id string) (address, source string, err error) {
	err = q.QueryRow(ctx, `DELETE FROM ip_addresses WHERE id = $1 RETURNING host(address), source`, id).
		Scan(&address, &source)
	if db.IsNoRows(err) {
		return "", "", errAddressNotFound()
	}
	return formatAddrText(address), source, err
}
