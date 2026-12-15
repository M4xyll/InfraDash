package discovery

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/pkg/protocol"
)

// interfaceRow is one asset_interfaces row in a jsonb_to_recordset batch.
type interfaceRow struct {
	Name      string   `json:"name"`
	MAC       string   `json:"mac"`
	Addresses []string `json:"addresses"`
	MTU       *int     `json:"mtu"`
	SpeedMbps *int     `json:"speed_mbps"`
	IsUp      bool     `json:"is_up"`
	IsUplink  bool     `json:"is_uplink"`
	IsVirtual bool     `json:"is_virtual"`
}

// interfaceRows normalises the reported interfaces: unnamed entries dropped,
// duplicate names collapsed (first wins, the name is the primary key).
func interfaceRows(list []protocol.NetInterface) []interfaceRow {
	out := make([]interfaceRow, 0, len(list))
	seen := map[string]bool{}
	for _, in := range list {
		name := clean(in.Name, maxShortLen)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		addrs := make([]string, 0, len(in.Addresses))
		for _, a := range in.Addresses {
			if a = clean(a, 64); a != "" {
				addrs = append(addrs, a)
			}
		}
		out = append(out, interfaceRow{
			Name: name, MAC: strings.ToLower(clean(in.MAC, 64)), Addresses: addrs,
			MTU: optInt(in.MTU), SpeedMbps: optInt(in.SpeedMbps),
			IsUp: in.IsUp, IsUplink: in.IsUplink, IsVirtual: in.IsVirtual,
		})
	}
	return out
}

// replaceInterfaces makes asset_interfaces mirror the reported list. Rows are
// upserted rather than deleted and re-inserted so the rx/tx rates maintained
// by the telemetry module from live metrics survive an inventory.
func replaceInterfaces(ctx context.Context, tx pgx.Tx, assetID string, list []protocol.NetInterface) error {
	rows := interfaceRows(list)
	payload, err := jsonParam(rows)
	if err != nil {
		return err
	}
	if len(rows) > 0 {
		_, err = tx.Exec(ctx, `
			INSERT INTO asset_interfaces AS i (asset_id, name, mac, addresses, mtu, speed_mbps, is_up, is_uplink, is_virtual, updated_at)
			SELECT $1, x.name, x.mac, x.addresses, x.mtu, x.speed_mbps, x.is_up, x.is_uplink, x.is_virtual, now()
			FROM jsonb_to_recordset($2::jsonb) AS x(name text, mac text, addresses text[], mtu integer,
			     speed_mbps integer, is_up boolean, is_uplink boolean, is_virtual boolean)
			ORDER BY x.name
			ON CONFLICT (asset_id, name) DO UPDATE SET
				mac = EXCLUDED.mac, addresses = EXCLUDED.addresses, mtu = EXCLUDED.mtu,
				speed_mbps = EXCLUDED.speed_mbps, is_up = EXCLUDED.is_up, is_uplink = EXCLUDED.is_uplink,
				is_virtual = EXCLUDED.is_virtual, updated_at = now()`, assetID, payload)
		if err != nil {
			return err
		}
	}
	names := make([]string, len(rows))
	for i, r := range rows {
		names[i] = r.Name
	}
	_, err = tx.Exec(ctx, `DELETE FROM asset_interfaces WHERE asset_id = $1 AND NOT (name = ANY($2::text[]))`, assetID, names)
	return err
}
