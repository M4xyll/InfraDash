package ipam_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/netip"
	"sync"
	"testing"

	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/modules/ipam"
)

func TestSlotsAndFree(t *testing.T) {
	h := newHarness(t)
	a := h.admin
	sub := h.createSubnet(map[string]any{"cidr": "10.10.0.0/28", "gateway": "10.10.0.1"})
	h.createAddress(map[string]any{"address": "10.10.0.3", "status": "reserved", "description": "printer"})
	h.createAddress(map[string]any{"address": "10.10.0.15", "status": "deprecated"}) // on the broadcast

	res := a.Do(http.MethodGet, "/api/v1/ipam/subnets/"+sub.ID+"/slots", nil).Expect(t, http.StatusOK)
	var raw struct {
		Items []json.RawMessage `json:"items"`
	}
	res.JSON(t, &raw)
	assertExactKeys(t, "SubnetSlot", raw.Items[2], "address", "status", "ip")
	if field(t, raw.Items[2], "ip") != "null" {
		t.Fatal("a free slot has ip = null")
	}
	var slots httpx.List[ipam.SubnetSlot]
	res.JSON(t, &slots)
	if slots.Total != 16 || len(slots.Items) != 16 || slots.Limit != 256 || slots.Offset != 0 {
		t.Fatalf("slots page %+v", slots)
	}
	want := map[int]string{0: "network", 1: "gateway", 2: "free", 3: "reserved", 14: "free", 15: "deprecated"}
	for i, st := range want {
		if slots.Items[i].Status != st || slots.Items[i].Address != fmt.Sprintf("10.10.0.%d", i) {
			t.Fatalf("slot %d = %+v, want %s", i, slots.Items[i], st)
		}
	}
	if slots.Items[3].IP == nil || slots.Items[3].IP.Description != "printer" {
		t.Fatalf("recorded slot must carry its address: %+v", slots.Items[3])
	}
	a.Do(http.MethodGet, "/api/v1/ipam/subnets/"+sub.ID+"/slots?offset=14&limit=5", nil).Expect(t, http.StatusOK).JSON(t, &slots)
	if slots.Total != 16 || len(slots.Items) != 2 || slots.Items[0].Address != "10.10.0.14" || slots.Offset != 14 || slots.Limit != 5 {
		t.Fatalf("tail page %+v", slots)
	}
	a.Do(http.MethodGet, "/api/v1/ipam/subnets/"+sub.ID+"/slots?offset=16", nil).Expect(t, http.StatusOK).JSON(t, &slots)
	if slots.Total != 16 || len(slots.Items) != 0 {
		t.Fatalf("beyond the end %+v", slots)
	}
	for _, q := range []string{"?limit=1025", "?limit=0", "?offset=-1", "?offset=x"} {
		a.Do(http.MethodGet, "/api/v1/ipam/subnets/"+sub.ID+"/slots"+q, nil).Expect(t, http.StatusUnprocessableEntity)
	}

	// The offset spans a whole /8, beyond the generic pagination bound.
	big := h.createSubnet(map[string]any{"cidr": "10.0.0.0/8"})
	a.Do(http.MethodGet, "/api/v1/ipam/subnets/"+big.ID+"/slots?offset=16777214&limit=1024", nil).Expect(t, http.StatusOK).JSON(t, &slots)
	if slots.Total != 16777216 || len(slots.Items) != 2 || slots.Items[1].Address != "10.255.255.255" || slots.Items[1].Status != "broadcast" {
		t.Fatalf("end of /8 %+v", slots)
	}

	v6 := h.createSubnet(map[string]any{"cidr": "2001:db8::/64", "gateway": "2001:db8::1"})
	a.Do(http.MethodGet, "/api/v1/ipam/subnets/"+v6.ID+"/slots", nil).Expect(t, http.StatusUnprocessableEntity)
	a.Do(http.MethodGet, "/api/v1/ipam/subnets/7b0c8f3e-5d2a-4f6e-9b1c-2a3d4e5f6a7b/slots", nil).Expect(t, http.StatusNotFound)

	// Free listing skips network, gateway, recorded and broadcast addresses.
	var free httpx.Items[string]
	a.Do(http.MethodGet, "/api/v1/ipam/subnets/"+sub.ID+"/free?limit=3", nil).Expect(t, http.StatusOK).JSON(t, &free)
	if fmt.Sprint(free.Items) != "[10.10.0.2 10.10.0.4 10.10.0.5]" {
		t.Fatalf("free = %v", free.Items)
	}
	a.Do(http.MethodGet, "/api/v1/ipam/subnets/"+sub.ID+"/free?limit=256", nil).Expect(t, http.StatusOK).JSON(t, &free)
	if len(free.Items) != 12 || free.Items[11] != "10.10.0.14" {
		t.Fatalf("all free = %v", free.Items)
	}
	a.Do(http.MethodGet, "/api/v1/ipam/subnets/"+v6.ID+"/free?limit=2", nil).Expect(t, http.StatusOK).JSON(t, &free)
	if fmt.Sprint(free.Items) != "[2001:db8::2 2001:db8::3]" {
		t.Fatalf("v6 free = %v", free.Items)
	}
	for _, q := range []string{"?limit=0", "?limit=257"} {
		a.Do(http.MethodGet, "/api/v1/ipam/subnets/"+sub.ID+"/free"+q, nil).Expect(t, http.StatusUnprocessableEntity)
	}
	var defaults httpx.Items[string]
	a.Do(http.MethodGet, "/api/v1/ipam/subnets/"+big.ID+"/free", nil).Expect(t, http.StatusOK).JSON(t, &defaults)
	// 10.10.0.0/28 is inside the /8: its recorded rows and nothing else are skipped.
	if len(defaults.Items) != 10 || defaults.Items[0] != "10.0.0.1" {
		t.Fatalf("default free of /8 = %v", defaults.Items)
	}
}

func TestFreeWalkAcrossPages(t *testing.T) {
	h := newHarness(t)
	sub := h.createSubnet(map[string]any{"cidr": "10.20.0.0/20"})
	// More recorded rows than one page of the walk, then a hole.
	h.exec(`INSERT INTO ip_addresses (address, status, subnet_id)
		SELECT '10.20.0.0'::inet + g, 'reserved', $1 FROM generate_series(1, 1500) g WHERE g <> 1200`, sub.ID)
	var free httpx.Items[string]
	h.admin.Do(http.MethodGet, "/api/v1/ipam/subnets/"+sub.ID+"/free?limit=3", nil).Expect(t, http.StatusOK).JSON(t, &free)
	if fmt.Sprint(free.Items) != "[10.20.4.176 10.20.5.221 10.20.5.222]" {
		t.Fatalf("free = %v", free.Items)
	}
	var ip ipam.IPAddress
	h.admin.Do(http.MethodPost, "/api/v1/ipam/subnets/"+sub.ID+"/allocate", map[string]any{"status": "reserved"}).
		Expect(t, http.StatusCreated).JSON(t, &ip)
	if ip.Address != "10.20.4.176" {
		t.Fatalf("allocated %s, want the hole 10.20.4.176", ip.Address)
	}
	if u := h.getSubnet(sub.ID).Usage; u.Reserved != 1500 || u.Free != "2594" {
		t.Fatalf("usage %+v", u)
	}
}

func TestAllocate(t *testing.T) {
	h := newHarness(t)
	a := h.admin
	web := h.server("web")
	sub := h.createSubnet(map[string]any{"cidr": "192.0.2.0/29", "gateway": "192.0.2.1"})

	var first ipam.IPAddress
	a.Do(http.MethodPost, "/api/v1/ipam/subnets/"+sub.ID+"/allocate", map[string]any{
		"status": "reserved", "description": "future db", "dns_name": "DB.example",
	}).Expect(t, http.StatusCreated).JSON(t, &first)
	if first.Address != "192.0.2.2" || first.Status != "reserved" || first.DNSName != "db.example" ||
		first.Subnet == nil || first.Subnet.ID != sub.ID || first.Source != "manual" {
		t.Fatalf("first allocation %+v", first)
	}
	for body, f := range map[string]string{
		`{"status":"assigned"}`:                    "asset_id",
		`{"status":"dhcp"}`:                        "status",
		`{"status":"reserved","is_primary":true}`:  "is_primary",
		`{"status":"reserved","mac":"aa"}`:         "mac", // not part of the allocate contract
		`{"status":"assigned","asset_id":"bogus"}`: "asset_id",
	} {
		res := a.Do(http.MethodPost, "/api/v1/ipam/subnets/"+sub.ID+"/allocate", body)
		if res.Status != http.StatusUnprocessableEntity || !hasDetail(t, res, f) {
			t.Fatalf("%s: expected 422 on %s, got %d %s", body, f, res.Status, res.Body)
		}
	}
	res := a.Do(http.MethodPost, "/api/v1/ipam/subnets/"+sub.ID+"/allocate",
		`{"status":"assigned","asset_id":"7b0c8f3e-5d2a-4f6e-9b1c-2a3d4e5f6a7b"}`)
	if res.Status != http.StatusUnprocessableEntity || !hasDetail(t, res, "asset_id") {
		t.Fatalf("unknown asset: %d %s", res.Status, res.Body)
	}

	var p1, p2 ipam.IPAddress
	a.Do(http.MethodPost, "/api/v1/ipam/subnets/"+sub.ID+"/allocate", map[string]any{"status": "assigned", "asset_id": web, "is_primary": true}).
		Expect(t, http.StatusCreated).JSON(t, &p1)
	a.Do(http.MethodPost, "/api/v1/ipam/subnets/"+sub.ID+"/allocate", map[string]any{"status": "assigned", "asset_id": web, "is_primary": true}).
		Expect(t, http.StatusCreated).JSON(t, &p2)
	if p1.Address != "192.0.2.3" || p2.Address != "192.0.2.4" || !p2.IsPrimary || h.getAddress(p1.ID).IsPrimary {
		t.Fatalf("primary allocations %+v / %+v", p1, p2)
	}
	a.Do(http.MethodPost, "/api/v1/ipam/subnets/"+sub.ID+"/allocate", map[string]any{"status": "reserved"}).Expect(t, http.StatusCreated)
	a.Do(http.MethodPost, "/api/v1/ipam/subnets/"+sub.ID+"/allocate", map[string]any{"status": "reserved"}).Expect(t, http.StatusCreated)
	res = a.Do(http.MethodPost, "/api/v1/ipam/subnets/"+sub.ID+"/allocate", map[string]any{"status": "reserved"})
	if res.Status != http.StatusConflict || res.ErrorCode() != "conflict" {
		t.Fatalf("full subnet: %d %s", res.Status, res.Body)
	}
	if u := h.getSubnet(sub.ID).Usage; u.Free != "0" || u.UtilizationPct != 100 {
		t.Fatalf("usage of a full subnet %+v", u)
	}
	a.Do(http.MethodPost, "/api/v1/ipam/subnets/7b0c8f3e-5d2a-4f6e-9b1c-2a3d4e5f6a7b/allocate", map[string]any{"status": "reserved"}).
		Expect(t, http.StatusNotFound)

	// Allocating from a parent links the address to the most specific subnet.
	parent := h.createSubnet(map[string]any{"cidr": "198.51.100.0/24"})
	child := h.createSubnet(map[string]any{"cidr": "198.51.100.0/28"})
	var nested ipam.IPAddress
	a.Do(http.MethodPost, "/api/v1/ipam/subnets/"+parent.ID+"/allocate", map[string]any{"status": "reserved"}).
		Expect(t, http.StatusCreated).JSON(t, &nested)
	if nested.Address != "198.51.100.1" || nested.Subnet == nil || nested.Subnet.ID != child.ID {
		t.Fatalf("nested allocation %+v", nested)
	}
	// IPv6 never hands out the subnet-router anycast address.
	v6 := h.createSubnet(map[string]any{"cidr": "2001:db8:5::/64"})
	var six ipam.IPAddress
	a.Do(http.MethodPost, "/api/v1/ipam/subnets/"+v6.ID+"/allocate", map[string]any{"status": "reserved"}).
		Expect(t, http.StatusCreated).JSON(t, &six)
	if six.Address != "2001:db8:5::1" || six.Version != 6 {
		t.Fatalf("v6 allocation %+v", six)
	}

	if n := authtest.CountAudit(t, h.pool, "ipam.address.allocate", true); n != 7 {
		t.Fatalf("allocate audits = %d", n)
	}
}

// allocateConcurrently runs n parallel allocations through the HTTP API with a
// bearer token (no shared cookie state) and returns the statuses and the
// allocated addresses.
func allocateConcurrently(t *testing.T, h *harness, subnetID string, n int) (statuses map[int]int, allocated []string) {
	t.Helper()
	token := authtest.InsertAPIToken(t, h.pool, h.me.User.ID, "api", []string{"ipam:read", "ipam:write"})
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		start = make(chan struct{})
	)
	statuses = map[int]int{}
	for range n {
		wg.Go(func() {
			c := &authtest.Client{T: t, Handler: h.h, Bearer: token}
			<-start
			res := c.Do(http.MethodPost, "/api/v1/ipam/subnets/"+subnetID+"/allocate", map[string]any{"status": "reserved"})
			mu.Lock()
			defer mu.Unlock()
			statuses[res.Status]++
			if res.Status == http.StatusCreated {
				var ip ipam.IPAddress
				if err := json.Unmarshal(res.Body, &ip); err != nil {
					t.Errorf("decode: %v", err)
					return
				}
				allocated = append(allocated, ip.Address)
			}
		})
	}
	close(start)
	wg.Wait()
	return statuses, allocated
}

func TestAllocateConcurrency(t *testing.T) {
	h := newHarness(t)
	sub := h.createSubnet(map[string]any{"cidr": "10.50.0.0/24", "gateway": "10.50.0.1"})
	// A manual row in the middle of the range must be skipped too.
	h.createAddress(map[string]any{"address": "10.50.0.5", "status": "reserved"})

	const n = 40
	statuses, allocated := allocateConcurrently(t, h, sub.ID, n)
	if statuses[http.StatusCreated] != n {
		t.Fatalf("statuses %v", statuses)
	}
	seen := map[string]bool{}
	r := netip.MustParsePrefix("10.50.0.0/24")
	for _, s := range allocated {
		a := netip.MustParseAddr(s)
		if seen[s] {
			t.Fatalf("address %s allocated twice", s)
		}
		seen[s] = true
		if !r.Contains(a) || s == "10.50.0.0" || s == "10.50.0.1" || s == "10.50.0.5" || s == "10.50.0.255" {
			t.Fatalf("allocated a non-free address %s", s)
		}
	}
	// Serialised on the subnet row, the allocations fill the range densely.
	for i := 2; i <= 42; i++ {
		if a := fmt.Sprintf("10.50.0.%d", i); a != "10.50.0.5" && !seen[a] {
			t.Fatalf("hole at %s: allocations are not dense", a)
		}
	}
	var rows int
	h.scalar(&rows, `SELECT count(*) FROM ip_addresses WHERE subnet_id = $1`, sub.ID)
	if rows != n+1 {
		t.Fatalf("rows = %d", rows)
	}
}

func TestAllocateConcurrencyUntilFull(t *testing.T) {
	h := newHarness(t)
	sub := h.createSubnet(map[string]any{"cidr": "10.60.0.0/28"}) // 14 usable
	statuses, allocated := allocateConcurrently(t, h, sub.ID, 24)
	if statuses[http.StatusCreated] != 14 || statuses[http.StatusConflict] != 10 {
		t.Fatalf("statuses %v", statuses)
	}
	seen := map[string]bool{}
	for _, s := range allocated {
		if seen[s] {
			t.Fatalf("address %s allocated twice", s)
		}
		seen[s] = true
	}
	if u := h.getSubnet(sub.ID).Usage; u.Free != "0" || u.Reserved != 14 {
		t.Fatalf("usage %+v", u)
	}
}
