package ipam_test

import (
	"net/http"
	"testing"

	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/modules/ipam"
)

func TestSubnetsCRUD(t *testing.T) {
	h := newHarness(t)
	a := h.admin

	res := a.Do(http.MethodPost, "/api/v1/ipam/subnets", map[string]any{"cidr": "10.0.0.7/24"}).Expect(t, http.StatusCreated)
	assertExactKeys(t, "Subnet", res.Body, subnetKeys...)
	assertExactKeys(t, "SubnetUsage", []byte(field(t, res.Body, "usage")), usageKeys...)
	for _, k := range []string{"location", "routed_to", "vlan_id", "gateway", "parent_subnet_id"} {
		if v := field(t, res.Body, k); v != "null" {
			t.Fatalf("%s = %s, want null", k, v)
		}
	}
	for _, k := range []string{"dns_servers", "tags"} {
		if v := field(t, res.Body, k); v != "[]" {
			t.Fatalf("%s = %s, want []", k, v)
		}
	}
	var lan ipam.Subnet
	res.JSON(t, &lan)
	if lan.CIDR != "10.0.0.0/24" || lan.Version != 4 || lan.Usage.Size != "256" || lan.Usage.Free != "254" ||
		lan.Usage.UtilizationPct != 0 {
		t.Fatalf("created subnet %+v", lan)
	}

	// The CIDR is normalised before the uniqueness check.
	if res := a.Do(http.MethodPost, "/api/v1/ipam/subnets", map[string]any{"cidr": "10.0.0.200/24"}); res.Status != http.StatusConflict {
		t.Fatalf("duplicate cidr: %d %s", res.Status, res.Body)
	}

	loc := h.location("Paris DC")
	srv := h.server("edge-1")
	for _, c := range []struct {
		body  map[string]any
		field string
	}{
		{map[string]any{"cidr": "10.0.0.0/7"}, "cidr"},
		{map[string]any{"cidr": "2001:db8::/31"}, "cidr"},
		{map[string]any{"cidr": "10.1.0.0/24", "gateway": "10.2.0.1"}, "gateway"},
		{map[string]any{"cidr": "10.1.0.0/24", "location_id": "7b0c8f3e-5d2a-4f6e-9b1c-2a3d4e5f6a7b"}, "location_id"},
		{map[string]any{"cidr": "10.1.0.0/24", "routed_to_asset_id": "7b0c8f3e-5d2a-4f6e-9b1c-2a3d4e5f6a7b"}, "routed_to_asset_id"},
		{map[string]any{"cidr": "10.1.0.0/24", "vlan_id": 0}, "vlan_id"},
		{map[string]any{"cidr": "10.1.0.0/24", "unknown": 1}, "unknown"},
	} {
		res := a.Do(http.MethodPost, "/api/v1/ipam/subnets", c.body)
		if res.Status != http.StatusUnprocessableEntity || !hasDetail(t, res, c.field) {
			t.Fatalf("%v: expected 422 on %s, got %d %s", c.body, c.field, res.Status, res.Body)
		}
	}

	pub := h.createSubnet(map[string]any{
		"cidr": "203.0.113.0/24", "name": "Failover block", "description": "routed", "location_id": loc,
		"routed_to_asset_id": srv, "vlan_id": 42, "gateway": "203.0.113.254", "dns_servers": []string{"1.1.1.1", "2606:4700:4700::1111"},
		"is_public": true, "tags": []string{"Public", "ovh"},
	})
	if pub.Location == nil || pub.Location.Name != "Paris DC" || pub.RoutedTo == nil || pub.RoutedTo.Name != "edge-1" ||
		pub.RoutedTo.Kind != "server" || pub.RoutedTo.Status != "up" || *pub.VLANID != 42 || *pub.Gateway != "203.0.113.254" ||
		len(pub.DNSServers) != 2 || pub.DNSServers[1] != "2606:4700:4700::1111" || !pub.IsPublic ||
		len(pub.Tags) != 2 || pub.Tags[0] != "public" || pub.Usage.Free != "253" {
		t.Fatalf("full subnet %+v", pub)
	}
	v6 := h.createSubnet(map[string]any{"cidr": "2001:DB8:1::/48", "name": "v6"})
	if v6.CIDR != "2001:db8:1::/48" || v6.Version != 6 || v6.Usage.Size != "1208925819614629174706176" {
		t.Fatalf("v6 subnet %+v", v6)
	}

	// GET / 404.
	if got := h.getSubnet(pub.ID); got.Name != "Failover block" {
		t.Fatalf("get %+v", got)
	}
	a.Do(http.MethodGet, "/api/v1/ipam/subnets/7b0c8f3e-5d2a-4f6e-9b1c-2a3d4e5f6a7b", nil).Expect(t, http.StatusNotFound)
	a.Do(http.MethodGet, "/api/v1/ipam/subnets/not-a-uuid", nil).Expect(t, http.StatusNotFound)

	// PATCH: nullable fields clear, cidr is immutable but may be echoed.
	var patched ipam.Subnet
	res = a.Do(http.MethodPatch, "/api/v1/ipam/subnets/"+pub.ID, map[string]any{
		"cidr": "203.0.113.0/24", "name": "Block", "vlan_id": nil, "location_id": nil, "routed_to_asset_id": nil,
		"gateway": "203.0.113.1", "tags": nil, "is_public": false,
	}).Expect(t, http.StatusOK)
	res.JSON(t, &patched)
	if patched.Name != "Block" || patched.VLANID != nil || patched.Location != nil || patched.RoutedTo != nil ||
		*patched.Gateway != "203.0.113.1" || len(patched.Tags) != 0 || patched.IsPublic || patched.Description != "routed" ||
		len(patched.DNSServers) != 2 {
		t.Fatalf("patched %+v", patched)
	}
	if field(t, res.Body, "tags") != "[]" {
		t.Fatal("cleared tags must encode as []")
	}
	for body, f := range map[string]string{
		`{"cidr":"203.0.112.0/24"}`: "cidr",
		`{"gateway":"10.0.0.1"}`:    "gateway",
		`{"vlan_id":4095}`:          "vlan_id",
	} {
		res := a.Do(http.MethodPatch, "/api/v1/ipam/subnets/"+pub.ID, body)
		if res.Status != http.StatusUnprocessableEntity || !hasDetail(t, res, f) {
			t.Fatalf("%s: expected 422 on %s, got %d %s", body, f, res.Status, res.Body)
		}
	}
	a.Do(http.MethodPatch, "/api/v1/ipam/subnets/7b0c8f3e-5d2a-4f6e-9b1c-2a3d4e5f6a7b", `{"name":"x"}`).Expect(t, http.StatusNotFound)

	// List: sorted by cidr (IPv4 first), filters.
	var list httpx.List[ipam.Subnet]
	a.Do(http.MethodGet, "/api/v1/ipam/subnets", nil).Expect(t, http.StatusOK).JSON(t, &list)
	if list.Total != 3 || len(list.Items) != 3 || list.Items[0].CIDR != "10.0.0.0/24" ||
		list.Items[1].CIDR != "203.0.113.0/24" || list.Items[2].CIDR != "2001:db8:1::/48" || list.Limit != 50 {
		t.Fatalf("list %+v", list)
	}
	checks := map[string][]string{
		"?version=6":                   {"2001:db8:1::/48"},
		"?version=4&limit=1&offset=1":  {"203.0.113.0/24"},
		"?is_public=false&q=block":     {"203.0.113.0/24"},
		"?q=10.0.0.77":                 {"10.0.0.0/24"},
		"?q=2001:db8:1::5":             {"2001:db8:1::/48"},
		"?q=203.0.":                    {"203.0.113.0/24"},
		"?q=10.0.0.0/8":                {"10.0.0.0/24"},
		"?q=%25":                       {},
		"?location_id=" + loc:          {},
		"?q=ROUTED":                    {"203.0.113.0/24"},
		"?version=4&is_public=true":    {},
		"?q=v6&version=6&is_public=no": nil, // invalid boolean
	}
	for query, want := range checks {
		res := a.Do(http.MethodGet, "/api/v1/ipam/subnets"+query, nil)
		if want == nil {
			if res.Status != http.StatusUnprocessableEntity {
				t.Fatalf("%s: expected 422, got %d", query, res.Status)
			}
			continue
		}
		res.Expect(t, http.StatusOK).JSON(t, &list)
		if len(list.Items) != len(want) {
			t.Fatalf("%s: got %d items %+v, want %v", query, len(list.Items), list.Items, want)
		}
		for i, w := range want {
			if list.Items[i].CIDR != w {
				t.Fatalf("%s: item %d = %s, want %s", query, i, list.Items[i].CIDR, w)
			}
		}
	}
	if res := a.Do(http.MethodGet, "/api/v1/ipam/subnets?version=5", nil); res.Status != http.StatusUnprocessableEntity {
		t.Fatalf("version=5: %d", res.Status)
	}

	// DELETE.
	a.Do(http.MethodDelete, "/api/v1/ipam/subnets/"+v6.ID, nil).Expect(t, http.StatusNoContent)
	a.Do(http.MethodGet, "/api/v1/ipam/subnets/"+v6.ID, nil).Expect(t, http.StatusNotFound)
	a.Do(http.MethodDelete, "/api/v1/ipam/subnets/"+v6.ID, nil).Expect(t, http.StatusNotFound)

	if n := authtest.CountAudit(t, h.pool, "ipam.subnet.create", true); n != 3 {
		t.Fatalf("create audits = %d", n)
	}
	if n := authtest.CountAudit(t, h.pool, "ipam.subnet.update", true); n != 1 {
		t.Fatalf("update audits = %d", n)
	}
	if n := authtest.CountAudit(t, h.pool, "ipam.subnet.delete", true); n != 1 {
		t.Fatalf("delete audits = %d", n)
	}
}

// hasDetail reports whether an error response has a detail for field.
func hasDetail(t *testing.T, res *authtest.Response, f string) bool {
	t.Helper()
	var body struct {
		Error struct {
			Details map[string]string `json:"details"`
		} `json:"error"`
	}
	res.JSON(t, &body)
	_, ok := body.Error.Details[f]
	return ok
}

func TestSubnetNestingAndRelinking(t *testing.T) {
	h := newHarness(t)

	a16 := h.createSubnet(map[string]any{"cidr": "10.0.0.0/16", "name": "A"})
	for _, ip := range []string{"10.0.1.5", "10.0.1.6", "10.0.2.5", "10.1.0.1"} {
		h.createAddress(map[string]any{"address": ip, "status": "reserved"})
	}
	if h.subnetOf("10.0.1.5") != a16.ID || h.subnetOf("10.1.0.1") != "" {
		t.Fatal("addresses must link to their most specific subnet or none")
	}

	b24 := h.createSubnet(map[string]any{"cidr": "10.0.1.0/24", "name": "B"})
	if b24.ParentSubnetID == nil || *b24.ParentSubnetID != a16.ID {
		t.Fatalf("parent of B = %v", b24.ParentSubnetID)
	}
	if h.subnetOf("10.0.1.5") != b24.ID || h.subnetOf("10.0.1.6") != b24.ID || h.subnetOf("10.0.2.5") != a16.ID {
		t.Fatal("creating B must re-link its addresses only")
	}

	c8 := h.createSubnet(map[string]any{"cidr": "10.0.0.0/8", "name": "C"})
	if c8.ParentSubnetID != nil {
		t.Fatal("C has no parent")
	}
	if p := h.getSubnet(a16.ID).ParentSubnetID; p == nil || *p != c8.ID {
		t.Fatalf("parent of A = %v, want C", p)
	}
	if p := h.getSubnet(b24.ID).ParentSubnetID; p == nil || *p != a16.ID {
		t.Fatalf("parent of B = %v, want A (smallest strictly containing)", p)
	}
	if h.subnetOf("10.1.0.1") != c8.ID || h.subnetOf("10.0.2.5") != a16.ID || h.subnetOf("10.0.1.5") != b24.ID {
		t.Fatal("creating C must only adopt unlinked addresses")
	}

	d26 := h.createSubnet(map[string]any{"cidr": "10.0.1.0/26", "name": "D"})
	if h.subnetOf("10.0.1.5") != d26.ID || h.subnetOf("10.0.1.6") != d26.ID {
		t.Fatal("creating D must take the addresses from the less specific B")
	}
	// Usage counts by containment: A sees everything under 10.0/16.
	if u := h.getSubnet(a16.ID).Usage; u.Reserved != 3 {
		t.Fatalf("usage of A = %+v", u)
	}
	if u := h.getSubnet(c8.ID).Usage; u.Reserved != 4 {
		t.Fatalf("usage of C = %+v", u)
	}

	// Deleting nested subnets hands their addresses to the next most specific one.
	h.admin.Do(http.MethodDelete, "/api/v1/ipam/subnets/"+b24.ID, nil).Expect(t, http.StatusNoContent)
	h.admin.Do(http.MethodDelete, "/api/v1/ipam/subnets/"+d26.ID, nil).Expect(t, http.StatusNoContent)
	if h.subnetOf("10.0.1.5") != a16.ID || h.subnetOf("10.0.1.6") != a16.ID {
		t.Fatal("deleting D must re-link to A")
	}
	h.admin.Do(http.MethodDelete, "/api/v1/ipam/subnets/"+a16.ID, nil).Expect(t, http.StatusNoContent)
	if h.subnetOf("10.0.1.5") != c8.ID || h.subnetOf("10.0.2.5") != c8.ID {
		t.Fatal("deleting A must re-link to C")
	}
	var n int
	h.scalar(&n, `SELECT count(*) FROM ip_addresses`)
	if n != 4 {
		t.Fatalf("no address may be lost while a containing subnet remains, have %d", n)
	}
	var relinked int
	h.scalar(&relinked, `SELECT (metadata->>'relinked_addresses')::int FROM audit_logs
		WHERE action = 'ipam.subnet.delete' AND target_id = $1`, a16.ID)
	if relinked != 3 {
		t.Fatalf("audit relinked_addresses = %d, want 3", relinked)
	}

	// The last containing subnet takes its addresses with it.
	h.admin.Do(http.MethodDelete, "/api/v1/ipam/subnets/"+c8.ID, nil).Expect(t, http.StatusNoContent)
	h.scalar(&n, `SELECT count(*) FROM ip_addresses`)
	if n != 0 {
		t.Fatalf("cascade left %d addresses", n)
	}
	var deleted int
	h.scalar(&deleted, `SELECT (metadata->>'deleted_addresses')::int FROM audit_logs
		WHERE action = 'ipam.subnet.delete' AND target_id = $1`, c8.ID)
	if deleted != 4 {
		t.Fatalf("audit deleted_addresses = %d, want 4", deleted)
	}
}

func TestSubnetUsageAndSummary(t *testing.T) {
	h := newHarness(t)
	router, web := h.server("router"), h.server("web")

	lan := h.createSubnet(map[string]any{"cidr": "192.168.1.0/24", "gateway": "192.168.1.1"})
	if lan.Usage.Free != "253" || lan.Usage.UtilizationPct != 0.39 {
		t.Fatalf("empty usage with gateway %+v", lan.Usage)
	}
	for _, x := range []map[string]any{
		{"address": "192.168.1.1", "status": "assigned", "asset_id": router}, // the gateway itself
		{"address": "192.168.1.10", "status": "assigned", "asset_id": web},
		{"address": "192.168.1.11", "status": "reserved"},
		{"address": "192.168.1.12", "status": "dhcp"},
		{"address": "192.168.1.13", "status": "deprecated"},
		{"address": "192.168.1.0", "status": "reserved"},   // network: counted, not usable
		{"address": "192.168.1.255", "status": "reserved"}, // broadcast: counted, not usable
	} {
		h.createAddress(x)
	}
	u := h.getSubnet(lan.ID).Usage
	want := ipam.SubnetUsage{Size: "256", Assigned: 2, Reserved: 3, DHCP: 1, Deprecated: 1, Free: "249", UtilizationPct: 1.97}
	if u != want {
		t.Fatalf("usage = %+v, want %+v", u, want)
	}

	// A nested subnet: its addresses also count in the parent.
	child := h.createSubnet(map[string]any{"cidr": "192.168.1.128/25"})
	h.createAddress(map[string]any{"address": "192.168.1.130", "status": "dhcp"})
	if u := h.getSubnet(lan.ID).Usage; u.DHCP != 2 || u.Free != "248" {
		t.Fatalf("parent usage %+v", u)
	}
	if u := h.getSubnet(child.ID).Usage; u.DHCP != 1 || u.Free != "125" || u.Reserved != 1 {
		// 126 usable; .130 dhcp; .255 (reserved) is the child's broadcast too.
		t.Fatalf("child usage %+v", u)
	}

	pub := h.createSubnet(map[string]any{"cidr": "203.0.113.0/29", "is_public": true})
	h.createAddress(map[string]any{"address": "203.0.113.2", "status": "assigned", "asset_id": web})
	h.createAddress(map[string]any{"address": "198.51.100.7", "status": "assigned", "asset_id": web}) // no subnet
	h.createSubnet(map[string]any{"cidr": "2001:db8::/64", "gateway": "2001:db8::1"})
	h.createSubnet(map[string]any{"cidr": "2001:db8::/120"})
	h.createAddress(map[string]any{"address": "2001:db8::10", "status": "assigned", "asset_id": web})

	var s ipam.Summary
	res := h.admin.Do(http.MethodGet, "/api/v1/ipam/summary", nil).Expect(t, http.StatusOK)
	assertExactKeys(t, "Summary", res.Body, "subnets", "addresses", "v4", "v6", "public_v4_assigned")
	assertExactKeys(t, "Summary.v4", []byte(field(t, res.Body, "v4")), "size", "assigned", "reserved", "dhcp", "free", "utilization_pct")
	res.JSON(t, &s)
	if s.Subnets != 5 || s.Addresses != 11 || s.PublicV4Assigned != 1 {
		t.Fatalf("summary counts %+v", s)
	}
	// Top-level v4: 192.168.1.0/24 (free 248) + 203.0.113.0/29 (6 usable - 1 = 5).
	if s.V4.Size != "264" || s.V4.Free != "253" || s.V4.Assigned != 3 || s.V4.Reserved != 3 || s.V4.DHCP != 2 {
		t.Fatalf("v4 summary %+v", s.V4)
	}
	// Top-level v6: only the /64 (the /120 is nested): 2^64 - 1 usable - gateway - 1 row.
	if s.V6.Size != "18446744073709551616" || s.V6.Free != "18446744073709551613" || s.V6.Assigned != 1 {
		t.Fatalf("v6 summary %+v", s.V6)
	}
	_ = pub
}
