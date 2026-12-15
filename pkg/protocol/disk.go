package protocol

import (
	"math"
	"strings"
)

// networkFSTypes are network/shared filesystems. Agents report them (backup
// targets are often network mounts) but they are not the host's disk space.
var networkFSTypes = map[string]bool{
	"nfs": true, "nfs4": true, "cifs": true, "smb3": true, "smbfs": true, "ceph": true,
	"glusterfs": true, "9p": true, "virtiofs": true, "vboxsf": true, "lustre": true, "gpfs": true,
	"beegfs": true, "afs": true, "ocfs2": true, "gfs2": true, "davfs": true, "ncpfs": true,
}

// IsNetworkFS reports whether a filesystem type is a network/shared one.
func IsNetworkFS(fstype string) bool {
	return networkFSTypes[strings.ToLower(strings.TrimSpace(fstype))]
}

// DiskTotals is the host's local disk space over a filesystem list: the rule
// behind both the live disk_used/disk_total metrics and the inventory's
// disk_bytes, so the two never disagree.
//
// Network filesystems are skipped. Every mounted ZFS dataset reports the
// pool's free space in its own total, so a pool counts once: used = Σ dataset
// used, total = used + the pool's available space (the largest available
// among its datasets). Sums saturate: hostile values cannot wrap around.
func DiskTotals(fss []Filesystem) (used, total uint64) {
	type zpool struct{ used, avail uint64 }
	pools := map[string]*zpool{}
	for _, fs := range fss {
		if IsNetworkFS(fs.FSType) {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(fs.FSType), "zfs") {
			name, _, _ := strings.Cut(fs.Device, "/")
			p := pools[name]
			if p == nil {
				p = &zpool{}
				pools[name] = p
			}
			p.used = satAdd(p.used, fs.Used)
			if fs.Total >= fs.Used {
				p.avail = max(p.avail, fs.Total-fs.Used)
			}
			continue
		}
		used = satAdd(used, fs.Used)
		total = satAdd(total, fs.Total)
	}
	for _, p := range pools {
		used = satAdd(used, p.used)
		total = satAdd(total, satAdd(p.used, p.avail))
	}
	return used, total
}

func satAdd(a, b uint64) uint64 {
	if a > math.MaxUint64-b {
		return math.MaxUint64
	}
	return a + b
}
