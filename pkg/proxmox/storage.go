package proxmox

import (
	"context"
	"sort"
)

// NodeStorage returns GET /nodes/{node}/storage: every storage available to
// the node with its usage, sorted by id. Requires Datastore.Audit.
func (c *Client) NodeStorage(ctx context.Context, node string) ([]StorageStatus, error) {
	path, err := nodePath(node, "/storage")
	if err != nil {
		return nil, err
	}
	var w []wireStorage
	if err := c.get(ctx, path, nil, &w); err != nil {
		return nil, err
	}
	out := make([]StorageStatus, 0, len(w))
	for _, s := range w {
		if s.Storage == "" {
			continue
		}
		out = append(out, s.toStorageStatus())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Storage < out[j].Storage })
	return out, nil
}

// pveStorageTypes maps Proxmox storage plugin types onto the values accepted
// by storage_pools.type (see migrations/00004_storage_backups.sql).
var pveStorageTypes = map[string]string{
	"dir":         "dir",
	"lvm":         "lvm",
	"lvmthin":     "lvm-thin",
	"zfspool":     "zfs",
	"zfs":         "zfs", // ZFS over iSCSI
	"nfs":         "nfs",
	"cifs":        "cifs",
	"rbd":         "ceph",
	"cephfs":      "ceph",
	"iscsi":       "iscsi",
	"iscsidirect": "iscsi",
	"btrfs":       "btrfs",
	"pbs":         "pbs",
}

// StoragePoolType converts a Proxmox storage plugin type into the InfraDash
// storage pool type ("other" for unknown or exotic plugins: glusterfs, esxi...).
func StoragePoolType(pveType string) string {
	if t, ok := pveStorageTypes[pveType]; ok {
		return t
	}
	return "other"
}
