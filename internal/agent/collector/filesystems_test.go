package collector

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/disk"

	"github.com/infradash/infradash/pkg/protocol"
)

func TestSelectFilesystems(t *testing.T) {
	parts := []disk.PartitionStat{
		{Device: "/dev/sda2", Mountpoint: "/home", Fstype: "btrfs"},
		{Device: "/dev/sda2", Mountpoint: "/", Fstype: "btrfs"},
		{Device: "/dev/sda1", Mountpoint: "/boot/efi", Fstype: "vfat"},
		{Device: "tmpfs", Mountpoint: "/run", Fstype: "tmpfs"},
		{Device: "overlay", Mountpoint: "/var/lib/docker/overlay2/x/merged", Fstype: "overlay"},
		{Device: "/dev/loop3", Mountpoint: "/snap/core/1", Fstype: "squashfs"},
		{Device: "lxcfs", Mountpoint: "/var/lib/lxcfs", Fstype: "fuse.lxcfs"},
		{Device: "cgroup2", Mountpoint: "/sys/fs/cgroup", Fstype: "cgroup2"},
		{Device: "/dev/sdb1", Mountpoint: "/srv/data", Fstype: "ext4", Opts: []string{"rw", "bind"}},
		{Device: "nas:/backups", Mountpoint: "/mnt/backups", Fstype: "nfs4"},
		{Device: "rpool/ROOT/pve-1", Mountpoint: "/rpool/ROOT/pve-1", Fstype: "zfs"},
		{Device: "rpool/data", Mountpoint: "/rpool/data", Fstype: "zfs"},
		{Device: "/dev/sdc1", Mountpoint: "/mnt/ntfs", Fstype: "fuseblk"},
	}
	names := func(ps []disk.PartitionStat) []string {
		var out []string
		for _, p := range ps {
			out = append(out, p.Mountpoint)
		}
		return out
	}
	got := names(SelectFilesystems(parts, true))
	want := []string{"/", "/boot/efi", "/mnt/ntfs", "/rpool/data", "/mnt/backups", "/rpool/ROOT/pve-1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("with network: %v\nwant %v", got, want)
	}
	if got := names(SelectFilesystems(parts, false)); reflect.DeepEqual(got, want) || contains(got, "/mnt/backups") {
		t.Fatalf("network filesystem kept: %v", got)
	}
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func TestDiskTotals(t *testing.T) {
	const gib = 1 << 30
	fss := []protocol.Filesystem{
		{Mountpoint: "/boot/efi", FSType: "vfat", Device: "/dev/sda1", Total: 1 * gib, Used: 0},
		{Mountpoint: "/mnt/backups", FSType: "nfs4", Device: "nas:/b", Total: 1000 * gib, Used: 900 * gib},
		// Two datasets of pool rpool sharing 80 GiB of free space.
		{Mountpoint: "/", FSType: "zfs", Device: "rpool/ROOT/pve-1", Total: 90 * gib, Used: 10 * gib},
		{Mountpoint: "/rpool/data", FSType: "zfs", Device: "rpool/data", Total: 100 * gib, Used: 20 * gib},
		{Mountpoint: "/tank", FSType: "zfs", Device: "tank", Total: 50 * gib, Used: 5 * gib},
	}
	used, total := DiskTotals(fss)
	// vfat 0/1 + rpool (10+20 used, 80 avail) + tank (5 used, 45 avail); NFS excluded.
	if used != 35*gib || total != (1+110+50)*gib {
		t.Fatalf("used = %d GiB, total = %d GiB", used/gib, total/gib)
	}
}

func TestFSProbeTimeoutAndPending(t *testing.T) {
	release := make(chan struct{})
	var calls atomic.Int32
	p := newFSProbe(50*time.Millisecond, func(_ context.Context, path string) (*disk.UsageStat, error) {
		calls.Add(1)
		if path == "/hung" {
			<-release
		}
		return &disk.UsageStat{Total: 10, Used: 4}, nil
	})
	if _, err := p.usage(context.Background(), "/hung"); !errors.Is(err, errStatTimeout) {
		t.Fatalf("first call: %v", err)
	}
	// The blocked statfs is not stacked up again.
	if _, err := p.usage(context.Background(), "/hung"); !errors.Is(err, errStatPending) {
		t.Fatalf("second call: %v", err)
	}
	if u, err := p.usage(context.Background(), "/ok"); err != nil || u.Total != 10 {
		t.Fatalf("healthy mount: %v, %v", u, err)
	}
	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := p.usage(context.Background(), "/hung"); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("mount never recovered")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if calls.Load() < 3 {
		t.Fatalf("calls = %d", calls.Load())
	}
}

func TestFSCollectorList(t *testing.T) {
	f := &fsCollector{
		partitions: func(context.Context) ([]disk.PartitionStat, error) {
			return []disk.PartitionStat{
				{Device: "/dev/sda1", Mountpoint: "/", Fstype: "ext4"},
				{Device: "/dev/sdb1", Mountpoint: "/broken", Fstype: "ext4"},
				{Device: "/dev/sdc1", Mountpoint: "/empty", Fstype: "ext4"},
			}, nil
		},
		probe: newFSProbe(time.Second, func(_ context.Context, path string) (*disk.UsageStat, error) {
			switch path {
			case "/broken":
				return nil, errors.New("permission denied")
			case "/empty":
				return &disk.UsageStat{}, nil
			}
			return &disk.UsageStat{Total: 100, Used: 150}, nil
		}),
	}
	got, err := f.list(context.Background(), true)
	if err == nil || len(got) != 1 || got[0].Mountpoint != "/" || got[0].Used != 100 {
		t.Fatalf("list = %+v, %v", got, err)
	}
}

// A /home hidden by ProtectHome=true is listed by the host's mount table with
// its real type but statfs sees the sandbox's tmpfs: it must be skipped, not
// reported with the tmpfs's size (RF-08).
func TestFSCollectorSkipsSandboxMaskedMounts(t *testing.T) {
	f := &fsCollector{
		partitions: func(context.Context) ([]disk.PartitionStat, error) {
			return []disk.PartitionStat{
				{Device: "/dev/sda1", Mountpoint: "/", Fstype: "ext4"},
				{Device: "/dev/nvme0n1p1", Mountpoint: "/home", Fstype: "xfs"},
			}, nil
		},
		probe: newFSProbe(time.Second, func(_ context.Context, path string) (*disk.UsageStat, error) {
			if path == "/home" {
				return &disk.UsageStat{Total: 21 << 30, Used: 64 << 10, Fstype: "tmpfs"}, nil
			}
			return &disk.UsageStat{Total: 100, Used: 50, Fstype: "ext2/ext3"}, nil
		}),
	}
	got, err := f.list(context.Background(), true)
	if len(got) != 1 || got[0].Mountpoint != "/" {
		t.Fatalf("list = %+v", got)
	}
	if err == nil || !strings.Contains(err.Error(), "/home: hidden from the agent by its service sandbox") {
		t.Fatalf("err = %v", err)
	}
}

func TestMaskedBySandbox(t *testing.T) {
	for _, c := range []struct {
		listed, stat string
		want         bool
	}{
		{"xfs", "tmpfs", true},
		{"vfat", "ramfs", true},
		{"ext4", "ext2/ext3", false},
		{"ext4", "", false},
		{"tmpfs", "tmpfs", false},
		{"zfs", "zfs", false},
	} {
		if got := MaskedBySandbox(c.listed, c.stat); got != c.want {
			t.Errorf("MaskedBySandbox(%q, %q) = %t", c.listed, c.stat, got)
		}
	}
}
