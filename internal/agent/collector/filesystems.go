package collector

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/disk"

	"github.com/infradash/infradash/pkg/protocol"
)

// statTimeout bounds each statfs call.
const statTimeout = 2 * time.Second

// pseudoFSTypes are never reported: memory-backed, kernel interfaces,
// container layers and read-only images (agent-protocol.md §7).
var pseudoFSTypes = map[string]bool{
	"tmpfs": true, "devtmpfs": true, "ramfs": true, "overlay": true, "overlayfs": true, "aufs": true,
	"squashfs": true, "erofs": true, "proc": true, "sysfs": true, "cgroup": true, "cgroup2": true,
	"nsfs": true, "autofs": true, "mqueue": true, "debugfs": true, "tracefs": true, "securityfs": true,
	"pstore": true, "bpf": true, "configfs": true, "hugetlbfs": true, "devpts": true, "binfmt_misc": true,
	"rpc_pipefs": true, "efivarfs": true, "fusectl": true, "selinuxfs": true, "nfsd": true,
	"iso9660": true, "udf": true, "fuse": true, "none": true, "rootfs": true,
}

// networkFSTypes are reported (backup targets may be network mounts) but are
// not local disk space: they are excluded from HostMetrics disk totals.
var networkFSTypes = map[string]bool{
	"nfs": true, "nfs4": true, "cifs": true, "smb3": true, "smbfs": true, "ceph": true,
	"glusterfs": true, "9p": true, "virtiofs": true, "vboxsf": true, "lustre": true, "gpfs": true,
	"beegfs": true, "afs": true, "ocfs2": true, "gfs2": true, "davfs": true, "ncpfs": true,
}

// isPseudoFS reports whether a filesystem type is excluded.
func isPseudoFS(fstype string) bool {
	return pseudoFSTypes[fstype] || strings.HasPrefix(fstype, "fuse.") || strings.HasPrefix(fstype, "cgroup")
}

// IsNetworkFS reports whether a filesystem type is a network/shared one.
func IsNetworkFS(fstype string) bool { return networkFSTypes[fstype] }

// MaskedBySandbox reports whether a mount, listed with its real type in the
// host's mount table (/proc/1/mountinfo), was statfs'ed as a memory
// filesystem: systemd covers paths hidden by ProtectHome=true/tmpfs or
// InaccessiblePaths= with a tmpfs-backed node in the service's namespace, so
// the numbers would be the tmpfs's, not the disk's. Such mounts are skipped
// rather than reported with wrong sizes.
func MaskedBySandbox(listedType, statType string) bool {
	memory := func(t string) bool { return t == "tmpfs" || t == "ramfs" }
	return statType != "" && memory(statType) && !memory(listedType)
}

// SelectFilesystems keeps real filesystems: pseudo types and bind mounts are
// dropped, and mounts of the same device are reported once (shortest
// mountpoint wins, e.g. "/" over a btrfs subvolume or a re-mount).
func SelectFilesystems(parts []disk.PartitionStat, includeNetwork bool) []disk.PartitionStat {
	cands := make([]disk.PartitionStat, 0, len(parts))
	for _, p := range parts {
		if p.Mountpoint == "" || p.Device == "" || isPseudoFS(p.Fstype) || hasFlag(p.Opts, "bind") {
			continue
		}
		if !includeNetwork && IsNetworkFS(p.Fstype) {
			continue
		}
		cands = append(cands, p)
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if li, lj := len(cands[i].Mountpoint), len(cands[j].Mountpoint); li != lj {
			return li < lj
		}
		return cands[i].Mountpoint < cands[j].Mountpoint
	})
	seenDev, seenMount := map[string]bool{}, map[string]bool{}
	out := cands[:0]
	for _, p := range cands {
		if seenDev[p.Device] || seenMount[p.Mountpoint] {
			continue
		}
		seenDev[p.Device], seenMount[p.Mountpoint] = true, true
		out = append(out, p)
	}
	return out
}

// DiskTotals sums used/total space over local filesystems for HostMetrics.
// Network filesystems are skipped. ZFS datasets of one pool share the pool's
// free space, so each pool counts once: used = Σ dataset used, total = used +
// the pool's available space (largest available among its datasets).
func DiskTotals(fss []protocol.Filesystem) (used, total uint64) {
	type zpool struct{ used, avail uint64 }
	pools := map[string]*zpool{}
	for _, fs := range fss {
		if IsNetworkFS(fs.FSType) {
			continue
		}
		if fs.FSType == "zfs" {
			name, _, _ := strings.Cut(fs.Device, "/")
			p := pools[name]
			if p == nil {
				p = &zpool{}
				pools[name] = p
			}
			p.used = saturatingAdd(p.used, fs.Used)
			if fs.Total >= fs.Used {
				p.avail = max(p.avail, fs.Total-fs.Used)
			}
			continue
		}
		used = saturatingAdd(used, fs.Used)
		total = saturatingAdd(total, fs.Total)
	}
	for _, p := range pools {
		used = saturatingAdd(used, p.used)
		total = saturatingAdd(total, saturatingAdd(p.used, p.avail))
	}
	return used, total
}

// fsCollector lists filesystems with their usage.
type fsCollector struct {
	partitions func(ctx context.Context) ([]disk.PartitionStat, error)
	probe      *fsProbe
}

func newFSCollector() *fsCollector {
	return &fsCollector{
		partitions: func(ctx context.Context) ([]disk.PartitionStat, error) {
			return disk.PartitionsWithContext(ctx, true)
		},
		probe: newFSProbe(statTimeout, disk.UsageWithContext),
	}
}

// list returns the selected filesystems with usage. Mounts whose statfs
// fails or times out are omitted; the error then lists them.
func (f *fsCollector) list(ctx context.Context, includeNetwork bool) ([]protocol.Filesystem, error) {
	parts, err := f.partitions(ctx)
	if err != nil {
		return []protocol.Filesystem{}, err
	}
	selected := SelectFilesystems(parts, includeNetwork)
	out := make([]protocol.Filesystem, 0, len(selected))
	var failed []string
	for _, p := range selected {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		u, err := f.probe.usage(ctx, p.Mountpoint)
		if err != nil {
			if !errors.Is(err, errStatPending) && len(failed) < 5 {
				failed = append(failed, fmt.Sprintf("%s: %v", p.Mountpoint, err))
			}
			continue
		}
		if u.Total == 0 {
			continue // empty pseudo mount that slipped through (e.g. an unconfigured autofs map)
		}
		if MaskedBySandbox(p.Fstype, u.Fstype) {
			if len(failed) < 5 {
				failed = append(failed, p.Mountpoint+": hidden from the agent by its service sandbox (ProtectHome=, InaccessiblePaths=…), size unknown")
			}
			continue
		}
		out = append(out, protocol.Filesystem{
			Mountpoint: p.Mountpoint, Device: p.Device, FSType: p.Fstype,
			Total: u.Total, Used: min(u.Used, u.Total),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Mountpoint < out[j].Mountpoint })
	if len(out) > protocol.MaxFilesystems {
		out = out[:protocol.MaxFilesystems]
	}
	if len(failed) > 0 {
		return out, fmt.Errorf("statfs failed: %s", strings.Join(failed, "; "))
	}
	return out, nil
}
