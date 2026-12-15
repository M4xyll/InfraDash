package discovery

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
)

func TestMatchBackupTargets(t *testing.T) {
	got := matchBackupTargets(
		map[string]string{"t1": "/mnt/backup/", "t2": "/srv/none", "t3": "/"},
		[]protocol.Filesystem{{Mountpoint: "/mnt/backup", Total: 100, Used: 40}, {Mountpoint: "/", Total: 10, Used: 1}},
	)
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	for _, c := range got {
		switch c.ID {
		case "t1":
			if c.Total != 100 || c.Used != 40 {
				t.Errorf("t1 = %+v", c)
			}
		case "t3":
			if c.Total != 10 || c.Used != 1 {
				t.Errorf("t3 = %+v", c)
			}
		default:
			t.Errorf("unexpected match %+v", c)
		}
	}
}

func TestLocalDiskTotal(t *testing.T) {
	got := localDiskTotal([]protocol.Filesystem{{Mountpoint: "/a", Total: math.MaxUint64}, {Mountpoint: "/b", Total: 5}})
	if got != math.MaxUint64 {
		t.Fatalf("total = %d, want saturated", got)
	}
	const gib = uint64(1) << 30
	// ZFS datasets share their pool's free space, network mounts are not
	// local disk, a duplicated mountpoint counts once.
	got = localDiskTotal([]protocol.Filesystem{
		{Mountpoint: "/", Device: "rpool/ROOT/pve-1", FSType: "zfs", Total: 900 * gib, Used: 100 * gib},
		{Mountpoint: "/rpool/data", Device: "rpool/data", FSType: "zfs", Total: 800 * gib, Used: 0},
		{Mountpoint: "/boot", Device: "/dev/sda1", FSType: "ext4", Total: 1 * gib, Used: 0},
		{Mountpoint: "/boot", Device: "/dev/sda1", FSType: "ext4", Total: 1 * gib, Used: 0},
		{Mountpoint: "/mnt/pve/nfs", Device: "nas:/export", FSType: "nfs4", Total: 50000 * gib},
	})
	if got != 901*gib {
		t.Fatalf("total = %d GiB, want 901", got/gib)
	}
}

func TestInterfaceRowsDedup(t *testing.T) {
	rows := interfaceRows([]protocol.NetInterface{{Name: "eth0", MTU: 1500}, {Name: "eth0"}, {Name: ""}, {Name: "eth1", SpeedMbps: 0}})
	if len(rows) != 2 || *rows[0].MTU != 1500 || rows[1].SpeedMbps != nil || rows[1].Addresses == nil {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestChangeSetDedup(t *testing.T) {
	cs := newChangeSet()
	cs.create("a", "vm")
	cs.update("a", "vm")
	cs.update("b", "vm")
	cs.update("b", "vm")
	cs.delete("c", "container")
	res := cs.result()
	if len(res.Created) != 1 || len(res.Updated) != 1 || len(res.Deleted) != 1 {
		t.Fatalf("result = %+v", res)
	}
	if empty := newChangeSet().result(); empty.Created == nil || empty.Updated == nil || empty.Deleted == nil {
		t.Fatal("result lists must never be nil")
	}
}

func TestNodeRefs(t *testing.T) {
	valid := []string{"pve:lab:node:pve1", "pve:standalone-x:node:x"}
	invalid := []string{"", "pve:lab:node:", "pve::node:x", "docker:x", "pve:lab:qemu:1", "zfs:node:x"}
	for _, r := range valid {
		if !validNodeRef(r) {
			t.Errorf("%q should be valid", r)
		}
	}
	for _, r := range invalid {
		if validNodeRef(r) {
			t.Errorf("%q should be invalid", r)
		}
	}
	if got := nodeNameFromRef("pve:lab:node:pve1"); got != "pve1" {
		t.Errorf("node name = %q", got)
	}
}

func TestGuestReportConversion(t *testing.T) {
	by, refs := latestReports("h", []protocol.GuestReport{
		{ExternalRef: "docker:a", CPUPercent: 1}, {ExternalRef: "docker:a", CPUPercent: 2}, {ExternalRef: ""},
		{ExternalRef: "pve:c:qemu:1"},
	})
	if len(refs) != 2 || by["agent:h:docker:a"].CPUPercent != 2 || refs[1] != "pve:c:qemu:1" {
		t.Fatalf("latestReports: %v %+v", refs, by)
	}
	s := sampleOf("id", protocol.GuestReport{CPUPercent: 250, MemoryUsed: 5, NetRxBps: 8000, DiskReadBps: 1})
	if *s.CPUPct != 250 || s.MemUsed != 5 || s.MemTotal != nil || s.NetRx != 8000 {
		t.Fatalf("sample = %+v", s)
	}
	if nan := sampleOf("id", protocol.GuestReport{CPUPercent: math.NaN()}); nan.CPUPct != nil {
		t.Fatal("NaN cpu must be dropped")
	}
	ts := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	lm := liveOf(s, ts)
	if lm.AssetID != "id" || !lm.TS.Equal(ts) || *lm.NetRxBps != 8000 || lm.DiskUsed != nil || lm.Load1 != nil {
		t.Fatalf("live = %+v", lm)
	}
}

func TestReporterScopes(t *testing.T) {
	bound, unbound := binding{Cluster: "c", Node: "n"}, binding{}
	agent, integration := ApplyOptions{Reporter: SourceAgent}, ApplyOptions{Reporter: SourceProxmox}
	cases := []struct {
		bind binding
		opts ApplyOptions
		want string
	}{
		{bound, integration, "proxmox"},
		{unbound, integration, ""},
		{bound, agent, "agent,proxmox"},
		{unbound, agent, "agent"},
		{unbound, ApplyOptions{}, "agent"},
	}
	for _, c := range cases {
		if joined := strings.Join(poolSourcesOwned(c.bind, c.opts), ","); joined != c.want {
			t.Errorf("poolSourcesOwned(bound=%v, reporter=%q) = %s, want %s", c.bind.ok(), c.opts.Reporter, joined, c.want)
		}
	}
}
