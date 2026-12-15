package discovery_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/discovery"
	"github.com/infradash/infradash/pkg/protocol"
)

// bigInventory has n guests (each with a disk and an address) and n
// containers.
func bigInventory(node string, n int, state string) *protocol.Inventory {
	inv := nodeInventory(node)
	inv.StoragePools = []protocol.StoragePool{{ExternalRef: storageRef(node, "local-lvm", false), Name: "local-lvm", Type: "lvm-thin", Total: 1 << 50}}
	for i := range n {
		g := qemu(1000+i, fmt.Sprintf("vm-%d", i), state, fmt.Sprintf("10.20.%d.%d", i/250, i%250+1))
		g.Disks = []protocol.GuestDisk{disk(1000+i, node, "local-lvm", 0, 10<<30)}
		inv.Guests = append(inv.Guests, g)
		inv.Containers = append(inv.Containers, container(fmt.Sprintf("%032x", i), fmt.Sprintf("c-%d", i), "img:1", state))
	}
	return inv
}

func TestApplyInventoryPerformance(t *testing.T) {
	e := newEnv(t)
	e.subnet("10.20.0.0/16")
	node := e.server("big", "agent", nil)

	for _, step := range []struct {
		name  string
		n     int
		state string
	}{
		{"create 500+500", 500, "running"},
		{"update 500+500", 500, "stopped"},
		{"unchanged 500+500", 500, "stopped"},
		{"create to 2000+2000", 2000, "stopped"},
	} {
		start := time.Now()
		res := e.apply(node, bigInventory("big", step.n, step.state), discovery.ApplyOptions{})
		d := time.Since(start)
		t.Logf("%-22s %8s  created=%d updated=%d deleted=%d", step.name, d.Round(time.Millisecond),
			len(res.Created), len(res.Updated), len(res.Deleted))
		// Generous bound: CI machines are slow; the log line gives the real figure.
		if d > 10*time.Second {
			t.Errorf("%s took %s", step.name, d)
		}
	}
	if n := e.count(`SELECT count(*) FROM assets WHERE parent_id = $1`, node); n != 4000 {
		t.Fatalf("children = %d", n)
	}
	if n := e.count(`SELECT count(*) FROM ip_addresses`); n != 2000 { // the host's 192.0.2.10 is outside 10.20/16
		t.Fatalf("addresses = %d", n)
	}
	if n := e.count(`SELECT count(*) FROM storage_allocations`); n != 2000 {
		t.Fatalf("allocations = %d", n)
	}

	reports := make([]protocol.GuestReport, 0, 4000)
	for _, g := range bigInventory("big", 2000, "running").Guests {
		reports = append(reports, protocol.GuestReport{ExternalRef: g.ExternalRef, State: "running", CPUPercent: 1})
	}
	start := time.Now()
	if err := e.rec.ApplyGuestReports(e.ctx, node, reports, time.Now()); err != nil {
		t.Fatal(err)
	}
	t.Logf("guest reports x2000     %8s", time.Since(start).Round(time.Millisecond))
}
