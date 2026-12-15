package ipam_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/modules/ipam"
)

// Regression: allocating from a parent subnet must never hand out the
// network, broadcast or gateway address of a nested subnet.
func TestParentWalksSkipNestedReservedAddresses(t *testing.T) {
	h := newHarness(t)
	a := h.admin
	parent := h.createSubnet(map[string]any{"cidr": "10.20.0.0/24"})
	child := h.createSubnet(map[string]any{"cidr": "10.20.0.0/29", "gateway": "10.20.0.1"})
	h.createSubnet(map[string]any{"cidr": "10.20.0.8/29"})
	reserved := map[string]bool{"10.20.0.0": true, "10.20.0.1": true, "10.20.0.7": true, "10.20.0.8": true, "10.20.0.15": true}

	var free httpx.Items[string]
	a.Do(http.MethodGet, "/api/v1/ipam/subnets/"+parent.ID+"/free?limit=12", nil).Expect(t, http.StatusOK).JSON(t, &free)
	want := "[10.20.0.2 10.20.0.3 10.20.0.4 10.20.0.5 10.20.0.6 10.20.0.9 10.20.0.10 10.20.0.11 10.20.0.12 10.20.0.13 10.20.0.14 10.20.0.16]"
	if fmt.Sprint(free.Items) != want {
		t.Fatalf("parent free = %v", free.Items)
	}

	for i := range 12 {
		var ip ipam.IPAddress
		a.Do(http.MethodPost, "/api/v1/ipam/subnets/"+parent.ID+"/allocate", map[string]any{"status": "reserved"}).
			Expect(t, http.StatusCreated).JSON(t, &ip)
		if reserved[ip.Address] || ip.Address != free.Items[i] {
			t.Fatalf("allocation %d = %s, want %s", i+1, ip.Address, free.Items[i])
		}
	}

	// The parent's grid flags the nested subnets' reserved positions.
	var slots httpx.List[ipam.SubnetSlot]
	a.Do(http.MethodGet, "/api/v1/ipam/subnets/"+parent.ID+"/slots?limit=17", nil).Expect(t, http.StatusOK).JSON(t, &slots)
	wantSlots := map[int]string{0: "network", 1: "gateway", 2: "reserved", 7: "broadcast", 8: "network", 15: "broadcast", 17 - 1: "reserved"}
	for i, st := range wantSlots {
		if slots.Items[i].Status != st {
			t.Fatalf("slot %d = %+v, want %s", i, slots.Items[i], st)
		}
	}

	// The child itself is unchanged: its own walk skips its reserved positions.
	a.Do(http.MethodGet, "/api/v1/ipam/subnets/"+child.ID+"/free?limit=10", nil).Expect(t, http.StatusOK).JSON(t, &free)
	if len(free.Items) != 0 {
		t.Fatalf("child free = %v (all usable addresses were allocated from the parent)", free.Items)
	}
}
