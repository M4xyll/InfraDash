package ipam_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/M4xyll/InfraDash/internal/server/httpx"
	"github.com/M4xyll/InfraDash/internal/server/modules/ipam"
)

func TestSubnetRanges(t *testing.T) {
	h := newHarness(t)
	a := h.admin
	v := h.viewer()
	sub := h.createSubnet(map[string]any{"cidr": "10.30.0.0/24", "gateway": "10.30.0.254"})

	// A viewer may list the ranges but not change them.
	v.Do(http.MethodGet, "/api/v1/ipam/subnets/"+sub.ID+"/ranges", nil).Expect(t, http.StatusOK)
	v.Do(http.MethodPost, "/api/v1/ipam/subnets/"+sub.ID+"/ranges",
		map[string]any{"first": "10.30.0.10", "last": "10.30.0.19"}).Expect(t, http.StatusForbidden)

	// Unknown subnet.
	a.Do(http.MethodGet, "/api/v1/ipam/subnets/00000000-0000-0000-0000-000000000000/ranges", nil).
		Expect(t, http.StatusNotFound)
	a.Do(http.MethodPost, "/api/v1/ipam/subnets/00000000-0000-0000-0000-000000000000/ranges",
		map[string]any{"first": "10.30.0.10", "last": "10.30.0.19"}).Expect(t, http.StatusNotFound)

	res := a.Do(http.MethodPost, "/api/v1/ipam/subnets/"+sub.ID+"/ranges",
		map[string]any{"first": "10.30.0.10", "last": "10.30.0.19", "description": "leased block"}).
		Expect(t, http.StatusCreated)
	var env struct {
		Items []json.RawMessage `json:"items"`
	}
	res.JSON(t, &env)
	if len(env.Items) != 1 {
		t.Fatalf("ranges after create = %s", res.Body)
	}
	assertExactKeys(t, "SubnetRange", env.Items[0], "id", "first", "last", "description", "created_at")
	if field(t, env.Items[0], "first") != `"10.30.0.10"` || field(t, env.Items[0], "last") != `"10.30.0.19"` {
		t.Fatalf("range text = %s", env.Items[0])
	}
	var ranges httpx.List[ipam.SubnetRange]
	res.JSON(t, &ranges)
	if len(ranges.Items) != 1 {
		t.Fatalf("ranges after create = %+v", ranges)
	}
	created := ranges.Items[0]
	// The subnet detail carries the ranges and the range-aware usage.
	got := h.getSubnet(sub.ID)
	if len(got.Ranges) != 1 || got.Ranges[0].ID != created.ID {
		t.Fatalf("subnet ranges = %+v", got.Ranges)
	}
	if got.Usage.Free != "10" || got.Usage.NotOurs != "244" {
		t.Fatalf("usage = %+v, want free 10 (gateway is outside the ranges), not_ours 244", got.Usage)
	}

	// Validation: overlap, outside the usable range, wrong family, reversed.
	for name, body := range map[string]map[string]any{
		"overlap":       {"first": "10.30.0.19", "last": "10.30.0.25"},
		"network":       {"first": "10.30.0.0", "last": "10.30.0.5"},
		"broadcast":     {"first": "10.30.0.250", "last": "10.30.0.255"},
		"outside":       {"first": "10.31.0.1", "last": "10.31.0.5"},
		"wrong family":  {"first": "2001:db8::1", "last": "2001:db8::10"},
		"reversed":      {"first": "10.30.0.30", "last": "10.30.0.20"},
		"missing first": {"last": "10.30.0.40"},
		"bad address":   {"first": "nope", "last": "10.30.0.40"},
	} {
		res := a.Do(http.MethodPost, "/api/v1/ipam/subnets/"+sub.ID+"/ranges", body)
		if res.Status != http.StatusConflict && res.Status != http.StatusUnprocessableEntity {
			t.Fatalf("%s: status = %d, want 409 or 422", name, res.Status)
		}
	}

	// A manual address outside the ranges is rejected; inside is accepted.
	a.Do(http.MethodPost, "/api/v1/ipam/addresses", map[string]any{"address": "10.30.0.5"}).
		Expect(t, http.StatusUnprocessableEntity)
	a.Do(http.MethodPost, "/api/v1/ipam/addresses", map[string]any{"address": "10.30.0.12", "status": "reserved"}).
		Expect(t, http.StatusCreated)

	// The rejection is overridable with an explicit, confirmed flag: a block
	// where we own a single isolated address cannot be expressed as a range
	// need, but the address can be recorded by hand.
	var orphan ipam.IPAddress
	a.Do(http.MethodPost, "/api/v1/ipam/addresses", map[string]any{
		"address": "10.30.0.5", "status": "reserved", "override_owned": true,
	}).Expect(t, http.StatusCreated).JSON(t, &orphan)
	if orphan.Address != "10.30.0.5" || orphan.Status != "reserved" {
		t.Fatalf("override create = %+v", orphan)
	}
	// The row stays editable in place without the flag...
	a.Do(http.MethodPatch, "/api/v1/ipam/addresses/"+orphan.ID, map[string]any{"description": "single ip"}).
		Expect(t, http.StatusOK)
	// ...but moving it to another "not ours" address needs the flag again.
	a.Do(http.MethodPatch, "/api/v1/ipam/addresses/"+orphan.ID, map[string]any{"address": "10.30.0.6"}).
		Expect(t, http.StatusUnprocessableEntity)
	var moved ipam.IPAddress
	a.Do(http.MethodPatch, "/api/v1/ipam/addresses/"+orphan.ID, map[string]any{"address": "10.30.0.6", "override_owned": true}).
		Expect(t, http.StatusOK).JSON(t, &moved)
	if moved.Address != "10.30.0.6" {
		t.Fatalf("override move = %+v", moved)
	}
	a.Do(http.MethodDelete, "/api/v1/ipam/addresses/"+moved.ID, nil).Expect(t, http.StatusNoContent)

	// Allocation lands on the first free address of the ranges.
	var ip ipam.IPAddress
	a.Do(http.MethodPost, "/api/v1/ipam/subnets/"+sub.ID+"/allocate", map[string]any{"status": "reserved"}).
		Expect(t, http.StatusCreated).JSON(t, &ip)
	if ip.Address != "10.30.0.10" {
		t.Fatalf("allocated %s, want 10.30.0.10", ip.Address)
	}

	// Slots: outside the ranges is not_ours, inside is free/recorded.
	var slots httpx.List[ipam.SubnetSlot]
	a.Do(http.MethodGet, "/api/v1/ipam/subnets/"+sub.ID+"/slots?offset=5&limit=8", nil).
		Expect(t, http.StatusOK).JSON(t, &slots)
	if slots.Items[0].Address != "10.30.0.5" || slots.Items[0].Status != "not_ours" {
		t.Fatalf("slot 10.30.0.5 = %+v, want not_ours", slots.Items[0])
	}
	if slots.Items[5].Address != "10.30.0.10" || slots.Items[5].Status != "reserved" {
		t.Fatalf("slot 10.30.0.10 = %+v, want reserved", slots.Items[5])
	}
	if slots.Items[7].Address != "10.30.0.12" || slots.Items[7].Status != "reserved" {
		t.Fatalf("slot 10.30.0.12 = %+v, want reserved", slots.Items[7])
	}

	// The free listing only proposes addresses of the ranges.
	var free struct {
		Items []string `json:"items"`
	}
	a.Do(http.MethodGet, "/api/v1/ipam/subnets/"+sub.ID+"/free?limit=10", nil).
		Expect(t, http.StatusOK).JSON(t, &free)
	if len(free.Items) != 8 {
		t.Fatalf("free = %v, want 8 addresses (10 usable in the ranges - 2 recorded)", free.Items)
	}
	for _, f := range free.Items {
		if n := lastOctet(t, f); n < 10 || n > 19 {
			t.Fatalf("free address %s is outside the ranges", f)
		}
	}

	// The range list endpoint mirrors the detail.
	a.Do(http.MethodGet, "/api/v1/ipam/subnets/"+sub.ID+"/ranges", nil).Expect(t, http.StatusOK).JSON(t, &ranges)
	if len(ranges.Items) != 1 || ranges.Items[0].ID != created.ID {
		t.Fatalf("ranges = %+v", ranges)
	}

	// Delete an unknown range, then the real one.
	a.Do(http.MethodDelete, "/api/v1/ipam/subnets/"+sub.ID+"/ranges/00000000-0000-0000-0000-000000000000", nil).
		Expect(t, http.StatusNotFound)
	a.Do(http.MethodDelete, "/api/v1/ipam/subnets/"+sub.ID+"/ranges/"+created.ID, nil).Expect(t, http.StatusNoContent)

	got = h.getSubnet(sub.ID)
	if len(got.Ranges) != 0 {
		t.Fatalf("ranges after delete = %+v", got.Ranges)
	}
	if got.Usage.Free != "251" || got.Usage.NotOurs != "" {
		t.Fatalf("usage after delete = %+v, want the base /24 usage (2 rows + gateway) without not_ours", got.Usage)
	}
	a.Do(http.MethodGet, "/api/v1/ipam/subnets/"+sub.ID+"/ranges", nil).Expect(t, http.StatusOK).JSON(t, &ranges)
	if ranges.Total != 0 {
		t.Fatalf("ranges list after delete = %+v", ranges)
	}

	// The cap of 64 ranges per subnet.
	for i := 0; i < 64; i++ {
		first, last := fmt.Sprintf("10.30.0.%d", 20+2*i), fmt.Sprintf("10.30.0.%d", 21+2*i)
		a.Do(http.MethodPost, "/api/v1/ipam/subnets/"+sub.ID+"/ranges",
			map[string]any{"first": first, "last": last}).Expect(t, http.StatusCreated)
	}
	a.Do(http.MethodPost, "/api/v1/ipam/subnets/"+sub.ID+"/ranges",
		map[string]any{"first": "10.30.0.200", "last": "10.30.0.201"}).Expect(t, http.StatusConflict)
}

// lastOctet returns the last octet of a dotted-quad address.
func lastOctet(t *testing.T, s string) int {
	t.Helper()
	var a, b, c, d int
	if _, err := fmt.Sscanf(s, "%d.%d.%d.%d", &a, &b, &c, &d); err != nil {
		t.Fatalf("bad address %q: %v", s, err)
	}
	return d
}
