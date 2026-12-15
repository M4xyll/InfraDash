package protocol

import (
	"math"
	"testing"
)

func TestDiskTotalsCountsLocalSpaceOnce(t *testing.T) {
	const gib = uint64(1) << 30
	// Default Proxmox ZFS install: every dataset reports used + the pool's
	// free space as its total; plus an ext4 boot disk and an NFS backup mount.
	fss := []Filesystem{
		{Mountpoint: "/", Device: "rpool/ROOT/pve-1", FSType: "zfs", Total: 800 * gib, Used: 20 * gib},
		{Mountpoint: "/rpool", Device: "rpool", FSType: "zfs", Total: 780 * gib, Used: 0},
		{Mountpoint: "/rpool/data", Device: "rpool/data", FSType: "zfs", Total: 780 * gib, Used: 0},
		{Mountpoint: "/rpool/data/subvol-101-disk-0", Device: "rpool/data/subvol-101-disk-0", FSType: "zfs", Total: 8 * gib, Used: 2 * gib},
		{Mountpoint: "/tank", Device: "tank", FSType: "zfs", Total: 100 * gib, Used: 40 * gib},
		{Mountpoint: "/boot/efi", Device: "/dev/sda2", FSType: "vfat", Total: 1 * gib, Used: 0},
		{Mountpoint: "/mnt/pve/backup", Device: "nas:/backup", FSType: "nfs4", Total: 40000 * gib, Used: 9000 * gib},
		{Mountpoint: "/mnt/smb", Device: "//nas/share", FSType: "CIFS", Total: 1000 * gib, Used: 1 * gib},
	}
	used, total := DiskTotals(fss)
	// rpool: used 22, largest avail 780 -> 802; tank: 40 + 60 = 100; vfat 1.
	if wantUsed, wantTotal := 62*gib, 903*gib; used != wantUsed || total != wantTotal {
		t.Fatalf("DiskTotals = %d/%d GiB, want %d/%d GiB", used/gib, total/gib, wantUsed/gib, wantTotal/gib)
	}
	if u, tot := DiskTotals(nil); u != 0 || tot != 0 {
		t.Fatalf("empty list = %d/%d", u, tot)
	}
}

func TestDiskTotalsSaturates(t *testing.T) {
	huge := []Filesystem{
		{Mountpoint: "/a", FSType: "ext4", Total: math.MaxUint64, Used: math.MaxUint64},
		{Mountpoint: "/b", FSType: "ext4", Total: 1, Used: 1},
		{Mountpoint: "/c", Device: "p/x", FSType: "zfs", Total: math.MaxUint64, Used: 1},
	}
	if used, total := DiskTotals(huge); used != math.MaxUint64 || total != math.MaxUint64 {
		t.Fatalf("not saturated: %d/%d", used, total)
	}
}

func TestIsNetworkFS(t *testing.T) {
	for _, fs := range []string{"nfs", "nfs4", "cifs", "ceph", " NFS4 "} {
		if !IsNetworkFS(fs) {
			t.Errorf("%q should be a network filesystem", fs)
		}
	}
	for _, fs := range []string{"ext4", "zfs", "xfs", ""} {
		if IsNetworkFS(fs) {
			t.Errorf("%q is local", fs)
		}
	}
}
