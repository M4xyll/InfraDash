package collector

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
	"github.com/infradash/infradash/pkg/proxmox"
)

func TestParseZpoolList(t *testing.T) {
	out := []byte("rpool\t1992864825344\t1047683100672\ntank\t4000787030016\t12345\n\n")
	pools, err := ParseZpoolList(out)
	if err != nil || len(pools) != 2 {
		t.Fatalf("pools = %+v, %v", pools, err)
	}
	p := pools[0]
	if p.ExternalRef != "zfs:rpool" || p.Type != "zfs" || p.Total != 1992864825344 || p.Used != 1047683100672 ||
		!p.Enabled || p.Shared || p.Content == nil {
		t.Fatalf("pool = %+v", p)
	}
	for _, bad := range []string{"rpool\tx\t1\n", "only-name\n", "a\t1\t2\t3\n"} {
		if _, err := ParseZpoolList([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if pools, err := ParseZpoolList(nil); err != nil || pools == nil || len(pools) != 0 {
		t.Fatalf("empty output = %v, %v", pools, err)
	}
}

func TestZFSCollectorRunsWithoutShell(t *testing.T) {
	var gotBin string
	var gotArgs []string
	z := &zfsCollector{bin: "/usr/sbin/zpool", run: func(_ context.Context, bin string, args ...string) ([]byte, error) {
		gotBin, gotArgs = bin, args
		return []byte("tank\t100\t40\n"), nil
	}}
	pools, err := z.pools(context.Background())
	if err != nil || len(pools) != 1 || gotBin != "/usr/sbin/zpool" || strings.Join(gotArgs, " ") != "list -Hp -o name,size,alloc" {
		t.Fatalf("pools = %v, %v, %s %v", pools, err, gotBin, gotArgs)
	}
}

func TestRunCommandBoundsOutput(t *testing.T) {
	out, err := runCommand(context.Background(), "/bin/sh", "-c", "echo hello")
	if err != nil || strings.TrimSpace(string(out)) != "hello" {
		t.Skipf("no /bin/sh available: %v", err)
	}
	if _, err := runCommand(context.Background(), "/bin/sh", "-c", "head -c 2000000 /dev/zero"); err == nil {
		t.Fatal("oversized output accepted")
	}
	if _, err := runCommand(context.Background(), "/bin/sh", "-c", "echo boom >&2; exit 3"); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("stderr not reported: %v", err)
	}
}

func sampleInventory() *protocol.Inventory {
	return &protocol.Inventory{
		Host: protocol.HostInfo{Hostname: "pve1", BootTime: time.Unix(1000, 0)},
		Interfaces: []protocol.NetInterface{
			{Name: "eth1", Addresses: []string{"10.0.0.2/24", "10.0.0.1/24"}},
			{Name: "eth0", Addresses: []string{"203.0.113.10/24"}},
		},
		Filesystems: []protocol.Filesystem{{Mountpoint: "/", Total: 100, Used: 10}},
		Guests: []protocol.Guest{
			{ExternalRef: "pve:c:qemu:101", State: "running", IPAddresses: []string{"10.0.0.9", "10.0.0.8"}},
			{ExternalRef: "pve:c:qemu:100", State: "stopped"},
		},
		Containers:   []protocol.Container{{ExternalRef: "docker:a", State: "running", Status: "Up 3 hours"}},
		StoragePools: []protocol.StoragePool{{ExternalRef: "zfs:tank", Total: 100, Used: 50}},
	}
}

func TestInventoryHash(t *testing.T) {
	base := sampleInventory()
	h := InventoryHash(base)
	if len(h) != 64 {
		t.Fatalf("hash = %q", h)
	}

	// Usage numbers, status text, boot time and list order do not matter.
	same := sampleInventory()
	same.Filesystems[0].Used, same.Filesystems[0].Total = 99, 1000
	same.StoragePools[0].Used = 1
	same.Containers[0].Status = "Up 4 hours"
	same.Host.BootTime = time.Unix(2000, 0)
	same.Interfaces[0], same.Interfaces[1] = same.Interfaces[1], same.Interfaces[0]
	same.Guests[0].IPAddresses = []string{"10.0.0.8", "10.0.0.9"}
	if InventoryHash(same) != h {
		t.Fatal("volatile fields changed the hash")
	}
	if base.Interfaces[0].Name != "eth1" || base.Guests[0].IPAddresses[0] != "10.0.0.9" {
		t.Fatal("InventoryHash mutated its input")
	}

	// Structure and states do.
	for name, mutate := range map[string]func(*protocol.Inventory){
		"guest state":     func(i *protocol.Inventory) { i.Guests[1].State = "running" },
		"container state": func(i *protocol.Inventory) { i.Containers[0].State = "exited" },
		"new address": func(i *protocol.Inventory) {
			i.Interfaces[1].Addresses = append(i.Interfaces[1].Addresses, "10.0.0.3/24")
		},
		"filesystem gone":  func(i *protocol.Inventory) { i.Filesystems = nil },
		"complete flag":    func(i *protocol.Inventory) { i.GuestsComplete = true },
		"guest ip changed": func(i *protocol.Inventory) { i.Guests[0].IPAddresses = []string{"10.0.0.7"} },
	} {
		inv := sampleInventory()
		mutate(inv)
		if InventoryHash(inv) == h {
			t.Errorf("%s did not change the hash", name)
		}
	}
	if InventoryHash(nil) != "" {
		t.Fatal("nil inventory")
	}
}

func TestCombineStorage(t *testing.T) {
	tests := []struct {
		in   []storageOutcome
		want bool
	}{
		{[]storageOutcome{storageNotApplicable, storageNotApplicable}, false},
		{[]storageOutcome{storageComplete, storageNotApplicable}, true},
		{[]storageOutcome{storageComplete, storageComplete}, true},
		{[]storageOutcome{storageComplete, storageIncomplete}, false},
		{[]storageOutcome{storageIncomplete, storageNotApplicable}, false},
	}
	for _, tt := range tests {
		if got := combineStorage(tt.in...); got != tt.want {
			t.Errorf("combineStorage(%v) = %v", tt.in, got)
		}
	}
}

func TestProblemLogRateLimits(t *testing.T) {
	var buf bytes.Buffer
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	p := newProblemLog(slog.New(slog.NewTextHandler(&buf, nil)), func() time.Time { return now })
	boom := errors.New("socket: permission denied")

	if !p.failure("docker", boom) {
		t.Fatal("first failure must be logged")
	}
	for i := 0; i < 10; i++ {
		now = now.Add(10 * time.Second)
		if p.failure("docker", boom) {
			t.Fatal("repeated failure logged too soon")
		}
	}
	now = now.Add(problemLogEvery)
	if !p.failure("docker", boom) || !strings.Contains(buf.String(), "repeated=10") {
		t.Fatalf("periodic reminder missing: %s", buf.String())
	}
	p.success("docker")
	p.success("docker")
	if strings.Count(buf.String(), "collector recovered") != 1 {
		t.Fatalf("recovery logged %d times", strings.Count(buf.String(), "collector recovered"))
	}
	if !p.failure("docker", boom) {
		t.Fatal("a new failure after recovery must be logged")
	}
}

func TestGuardRecoversPanics(t *testing.T) {
	err := guard(func() error { panic("boom") })
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v", err)
	}
}

func TestSanitizeText(t *testing.T) {
	if got := sanitizeText("a\x1b[31m\n b\tc", 100); got != "a [31m b c" {
		t.Fatalf("got %q", got)
	}
	if got := sanitizeText("ééé", 3); got != "é" {
		t.Fatalf("got %q", got)
	}
}

func TestExplainProxmoxError(t *testing.T) {
	mismatch := &proxmox.FingerprintMismatchError{Got: "aa:bb"}
	got := explainProxmoxError(fmt.Errorf("discover: %w", mismatch))
	if !errors.Is(got, proxmox.ErrFingerprintMismatch) || !strings.Contains(got.Error(), "re-run the installer") {
		t.Fatalf("got %v", got)
	}
	other := errors.New("boom")
	if explainProxmoxError(other) != other {
		t.Fatal("other errors must pass through unchanged")
	}
}
