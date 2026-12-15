package inventory

import (
	"context"

	"github.com/infradash/infradash/internal/server/db"
)

// childAssets returns the direct children of id in their full API shape.
func childAssets(ctx context.Context, q db.Querier, id string) ([]Asset, error) {
	return queryAssets(ctx, q, ` WHERE a.parent_id = $1 ORDER BY `+kindRank+`, lower(a.name), a.id`, id)
}

// assetInterfaces returns the last reported network interfaces of an asset.
func assetInterfaces(ctx context.Context, q db.Querier, id string) ([]AssetInterface, error) {
	rows, err := q.Query(ctx, `
		SELECT name, mac, addresses, mtu, speed_mbps, is_up, is_uplink, is_virtual, rx_bps, tx_bps, updated_at
		  FROM asset_interfaces
		 WHERE asset_id = $1
		 ORDER BY is_uplink DESC, is_virtual, name`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AssetInterface{}
	for rows.Next() {
		var i AssetInterface
		if err := rows.Scan(&i.Name, &i.MAC, &i.Addresses, &i.MTU, &i.SpeedMbps, &i.IsUp, &i.IsUplink,
			&i.IsVirtual, &i.RxBps, &i.TxBps, &i.UpdatedAt); err != nil {
			return nil, err
		}
		if i.Addresses == nil {
			i.Addresses = []string{}
		}
		i.UpdatedAt = i.UpdatedAt.UTC()
		out = append(out, i)
	}
	return out, rows.Err()
}

// assetFilesystems returns the last reported filesystems of an asset.
func assetFilesystems(ctx context.Context, q db.Querier, id string) ([]AssetFilesystem, error) {
	rows, err := q.Query(ctx, `
		SELECT mountpoint, device, fstype, total_bytes, used_bytes, updated_at
		  FROM asset_filesystems
		 WHERE asset_id = $1
		 ORDER BY mountpoint`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AssetFilesystem{}
	for rows.Next() {
		var f AssetFilesystem
		if err := rows.Scan(&f.Mountpoint, &f.Device, &f.FSType, &f.TotalBytes, &f.UsedBytes, &f.UpdatedAt); err != nil {
			return nil, err
		}
		f.UpdatedAt = f.UpdatedAt.UTC()
		out = append(out, f)
	}
	return out, rows.Err()
}
