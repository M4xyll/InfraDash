package ipam_test

import (
	"net/http"
	"testing"

	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/modules/ipam"
)

func TestAddressesCRUD(t *testing.T) {
	h := newHarness(t)
	a := h.admin
	web := h.server("web-1")
	lan := h.createSubnet(map[string]any{"cidr": "10.0.0.0/24", "name": "lan"})

	for _, c := range []struct {
		body  map[string]any
		field string
	}{
		{map[string]any{"address": "10.0.0.5", "status": "assigned"}, "asset_id"},
		{map[string]any{"address": "10.0.0.5", "status": "assigned", "asset_id": "7b0c8f3e-5d2a-4f6e-9b1c-2a3d4e5f6a7b"}, "asset_id"},
		{map[string]any{"address": "10.0.0.5/32", "status": "reserved"}, "address"},
		{map[string]any{"address": "10.0.0.5", "status": "free"}, "status"},
		{map[string]any{"address": "10.0.0.5", "status": "reserved", "mac": "xx"}, "mac"},
		{map[string]any{"address": "10.0.0.5", "status": "reserved", "dns_name": "a..b"}, "dns_name"},
		{map[string]any{"address": "10.0.0.5", "status": "dhcp", "reserved_until": "2030-01-01T00:00:00Z"}, "reserved_until"},
	} {
		res := a.Do(http.MethodPost, "/api/v1/ipam/addresses", c.body)
		if res.Status != http.StatusUnprocessableEntity || !hasDetail(t, res, c.field) {
			t.Fatalf("%v: expected 422 on %s, got %d %s", c.body, c.field, res.Status, res.Body)
		}
	}

	res := a.Do(http.MethodPost, "/api/v1/ipam/addresses", map[string]any{
		"address": "10.0.0.5", "status": "assigned", "asset_id": web, "interface_name": "eth0", "is_primary": true,
		"dns_name": "Web-1.Example.com.", "mac": "AA-BB-CC-DD-EE-01", "description": "front",
	}).Expect(t, http.StatusCreated)
	assertExactKeys(t, "IPAddress", res.Body, addressKeys...)
	assertExactKeys(t, "IPAddress.subnet", []byte(field(t, res.Body, "subnet")), "id", "cidr", "name")
	assertExactKeys(t, "IPAddress.asset", []byte(field(t, res.Body, "asset")), "id", "kind", "name", "status")
	if field(t, res.Body, "reserved_until") != "null" {
		t.Fatal("reserved_until must be null")
	}
	var ip ipam.IPAddress
	res.JSON(t, &ip)
	if ip.Address != "10.0.0.5" || ip.Version != 4 || ip.Subnet == nil || ip.Subnet.ID != lan.ID || ip.Subnet.CIDR != "10.0.0.0/24" ||
		ip.Asset == nil || ip.Asset.Name != "web-1" || !ip.IsPrimary || ip.DNSName != "web-1.example.com" ||
		ip.MAC != "aa:bb:cc:dd:ee:01" || ip.Source != "manual" || ip.InterfaceName != "eth0" {
		t.Fatalf("created %+v", ip)
	}
	// Duplicates, including the IPv4-mapped IPv6 spelling.
	for _, addr := range []string{"10.0.0.5", "::ffff:10.0.0.5"} {
		res := a.Do(http.MethodPost, "/api/v1/ipam/addresses", map[string]any{"address": addr, "status": "reserved"})
		if res.Status != http.StatusConflict {
			t.Fatalf("duplicate %s: %d %s", addr, res.Status, res.Body)
		}
	}

	// Outside every subnet: subnet is null.
	orphan := h.createAddress(map[string]any{"address": "172.16.0.9", "status": "reserved",
		"reserved_until": "2031-01-02T03:04:05+01:00"})
	if orphan.Subnet != nil || orphan.ReservedUntil == nil || orphan.ReservedUntil.Format("2006-01-02T15:04:05Z07:00") != "2031-01-02T02:04:05Z" {
		t.Fatalf("orphan %+v", orphan)
	}
	v6 := h.createAddress(map[string]any{"address": "2001:DB8::A", "status": "assigned", "asset_id": web, "is_primary": true})
	if v6.Address != "2001:db8::a" || v6.Version != 6 || !v6.IsPrimary {
		t.Fatalf("v6 %+v", v6)
	}

	// One primary per asset and family: the IPv4 one moves, the IPv6 one stays.
	second := h.createAddress(map[string]any{"address": "10.0.0.6", "status": "assigned", "asset_id": web, "is_primary": true})
	if !second.IsPrimary || h.getAddress(ip.ID).IsPrimary || !h.getAddress(v6.ID).IsPrimary {
		t.Fatal("previous IPv4 primary must be unset, IPv6 primary kept")
	}
	// PATCH back to the first one.
	var patched ipam.IPAddress
	a.Do(http.MethodPatch, "/api/v1/ipam/addresses/"+ip.ID, map[string]any{"is_primary": true}).Expect(t, http.StatusOK).JSON(t, &patched)
	if !patched.IsPrimary || h.getAddress(second.ID).IsPrimary {
		t.Fatal("PATCH is_primary must unset the other primary")
	}

	// List and filters.
	var list httpx.List[ipam.IPAddress]
	a.Do(http.MethodGet, "/api/v1/ipam/addresses", nil).Expect(t, http.StatusOK).JSON(t, &list)
	if list.Total != 4 || list.Items[0].Address != "10.0.0.5" || list.Items[3].Address != "2001:db8::a" {
		t.Fatalf("list %+v", list)
	}
	for query, want := range map[string]int{
		"?status=reserved":         1,
		"?asset_id=" + web:         3,
		"?subnet_id=" + lan.ID:     2,
		"?version=6":               1,
		"?source=manual":           4,
		"?source=agent":            0,
		"?q=10.0.0":                2,
		"?q=172.16":                1,
		"?q=EXAMPLE":               1,
		"?q=web-1":                 3,
		"?q=aa:bb":                 1,
		"?q=%25":                   0,
		"?q=front&asset_id=" + web: 1,
	} {
		res := a.Do(http.MethodGet, "/api/v1/ipam/addresses"+query, nil).Expect(t, http.StatusOK)
		res.JSON(t, &list)
		if list.Total != want {
			t.Fatalf("%s: total %d, want %d", query, list.Total, want)
		}
	}
	for _, q := range []string{"?status=free", "?asset_id=x", "?version=5", "?source=api"} {
		a.Do(http.MethodGet, "/api/v1/ipam/addresses"+q, nil).Expect(t, http.StatusUnprocessableEntity)
	}

	// PATCH: status/reservation, address move re-links the subnet, rules.
	a.Do(http.MethodPatch, "/api/v1/ipam/addresses/"+second.ID, map[string]any{
		"status": "reserved", "asset_id": nil, "reserved_until": "2032-01-01T00:00:00Z", "address": "172.16.0.10",
	}).Expect(t, http.StatusOK).JSON(t, &patched)
	if patched.Status != "reserved" || patched.Asset != nil || patched.IsPrimary || patched.Subnet != nil ||
		patched.ReservedUntil == nil || patched.Address != "172.16.0.10" {
		t.Fatalf("patched %+v", patched)
	}
	a.Do(http.MethodPatch, "/api/v1/ipam/addresses/"+second.ID, map[string]any{"address": "10.0.0.7"}).
		Expect(t, http.StatusOK).JSON(t, &patched)
	if patched.Subnet == nil || patched.Subnet.ID != lan.ID {
		t.Fatalf("subnet not re-detected: %+v", patched)
	}
	if res := a.Do(http.MethodPatch, "/api/v1/ipam/addresses/"+second.ID, map[string]any{"address": "10.0.0.5"}); res.Status != http.StatusConflict {
		t.Fatalf("moving onto a recorded address: %d %s", res.Status, res.Body)
	}
	if res := a.Do(http.MethodPatch, "/api/v1/ipam/addresses/"+ip.ID, map[string]any{"asset_id": nil}); res.Status != http.StatusUnprocessableEntity {
		t.Fatalf("assigned without asset: %d", res.Status)
	}
	if res := a.Do(http.MethodPatch, "/api/v1/ipam/addresses/"+ip.ID, map[string]any{"asset_id": "7b0c8f3e-5d2a-4f6e-9b1c-2a3d4e5f6a7b"}); res.Status != http.StatusUnprocessableEntity || !hasDetail(t, res, "asset_id") {
		t.Fatalf("unknown asset: %d %s", res.Status, res.Body)
	}
	a.Do(http.MethodPatch, "/api/v1/ipam/addresses/7b0c8f3e-5d2a-4f6e-9b1c-2a3d4e5f6a7b", `{"description":"x"}`).Expect(t, http.StatusNotFound)

	// DELETE releases the address.
	a.Do(http.MethodDelete, "/api/v1/ipam/addresses/"+orphan.ID, nil).Expect(t, http.StatusNoContent)
	a.Do(http.MethodGet, "/api/v1/ipam/addresses/"+orphan.ID, nil).Expect(t, http.StatusNotFound)
	a.Do(http.MethodDelete, "/api/v1/ipam/addresses/"+orphan.ID, nil).Expect(t, http.StatusNotFound)

	for action, want := range map[string]int{"ipam.address.create": 4, "ipam.address.update": 3, "ipam.address.delete": 1} {
		if n := authtest.CountAudit(t, h.pool, action, true); n != want {
			t.Fatalf("%s audits = %d, want %d", action, n, want)
		}
	}
}

func TestDiscoveredAddressesConvertToManual(t *testing.T) {
	h := newHarness(t)
	a := h.admin
	host := h.server("pve-1")
	h.createSubnet(map[string]any{"cidr": "10.9.0.0/24"})
	var id string
	h.scalar(&id, `INSERT INTO ip_addresses (address, status, asset_id, interface_name, mac, source)
		VALUES ('10.9.0.20', 'assigned', $1, 'vmbr0', 'aa:bb:cc:00:00:01', 'agent') RETURNING id`, host)

	res := a.Do(http.MethodPatch, "/api/v1/ipam/addresses/"+id, map[string]any{"description": "mine"})
	if res.Status != http.StatusUnprocessableEntity || !hasDetail(t, res, "source") {
		t.Fatalf("editing an agent row: %d %s", res.Status, res.Body)
	}
	res = a.Do(http.MethodPatch, "/api/v1/ipam/addresses/"+id, map[string]any{"source": "proxmox"})
	if res.Status != http.StatusUnprocessableEntity {
		t.Fatalf("source=proxmox: %d", res.Status)
	}
	var ip ipam.IPAddress
	a.Do(http.MethodPatch, "/api/v1/ipam/addresses/"+id, map[string]any{"source": "manual", "description": "mine"}).
		Expect(t, http.StatusOK).JSON(t, &ip)
	if ip.Source != "manual" || ip.Description != "mine" || ip.InterfaceName != "vmbr0" || ip.Asset == nil {
		t.Fatalf("converted %+v", ip)
	}
	// Once manual, normal edits work.
	a.Do(http.MethodPatch, "/api/v1/ipam/addresses/"+id, map[string]any{"dns_name": "pve-1.lan"}).Expect(t, http.StatusOK)

	// Discovered rows can always be deleted.
	var other string
	h.scalar(&other, `INSERT INTO ip_addresses (address, status, asset_id, source)
		VALUES ('10.9.0.21', 'assigned', $1, 'proxmox') RETURNING id`, host)
	a.Do(http.MethodDelete, "/api/v1/ipam/addresses/"+other, nil).Expect(t, http.StatusNoContent)
}

func TestPermissions(t *testing.T) {
	h := newHarness(t)
	sub := h.createSubnet(map[string]any{"cidr": "10.0.0.0/24"})
	addr := h.createAddress(map[string]any{"address": "10.0.0.9", "status": "reserved"})

	viewer := h.viewer()
	reads := []string{"/api/v1/ipam/summary", "/api/v1/ipam/subnets", "/api/v1/ipam/subnets/" + sub.ID,
		"/api/v1/ipam/subnets/" + sub.ID + "/slots", "/api/v1/ipam/subnets/" + sub.ID + "/free",
		"/api/v1/ipam/addresses", "/api/v1/ipam/addresses/" + addr.ID}
	for _, p := range reads {
		viewer.Do(http.MethodGet, p, nil).Expect(t, http.StatusOK)
	}
	writes := []struct{ method, path, body string }{
		{http.MethodPost, "/api/v1/ipam/subnets", `{"cidr":"10.1.0.0/24"}`},
		{http.MethodPatch, "/api/v1/ipam/subnets/" + sub.ID, `{"name":"x"}`},
		{http.MethodDelete, "/api/v1/ipam/subnets/" + sub.ID, ""},
		{http.MethodPost, "/api/v1/ipam/subnets/" + sub.ID + "/allocate", `{"status":"reserved"}`},
		{http.MethodPost, "/api/v1/ipam/addresses", `{"address":"10.0.0.10","status":"reserved"}`},
		{http.MethodPatch, "/api/v1/ipam/addresses/" + addr.ID, `{"description":"x"}`},
		{http.MethodDelete, "/api/v1/ipam/addresses/" + addr.ID, ""},
	}
	readToken := authtest.InsertAPIToken(t, h.pool, h.me.User.ID, "api", []string{"ipam:read"})
	tokenClient := &authtest.Client{T: t, Handler: h.h, Bearer: readToken}
	anon := authtest.NewClient(t, h.h)
	for _, w := range writes {
		var body any
		if w.body != "" {
			body = w.body
		}
		viewer.Do(w.method, w.path, body).Expect(t, http.StatusForbidden)
		tokenClient.Do(w.method, w.path, body).Expect(t, http.StatusForbidden)
		anon.Do(w.method, w.path, body).Expect(t, http.StatusUnauthorized)
	}
	tokenClient.Do(http.MethodGet, "/api/v1/ipam/subnets", nil).Expect(t, http.StatusOK)
	anon.Do(http.MethodGet, "/api/v1/ipam/summary", nil).Expect(t, http.StatusUnauthorized)

	// A write-scoped token works without CSRF.
	writeToken := authtest.InsertAPIToken(t, h.pool, h.me.User.ID, "api", []string{"ipam:read", "ipam:write"})
	(&authtest.Client{T: t, Handler: h.h, Bearer: writeToken}).
		Do(http.MethodPost, "/api/v1/ipam/subnets/"+sub.ID+"/allocate", map[string]any{"status": "reserved"}).
		Expect(t, http.StatusCreated)
	// A cookie session without the CSRF header is refused.
	noCSRF := *h.admin
	noCSRF.CSRF = ""
	noCSRF.Do(http.MethodPost, "/api/v1/ipam/subnets", map[string]any{"cidr": "10.2.0.0/24"}).Expect(t, http.StatusForbidden)
	if n := authtest.CountAudit(t, h.pool, "ipam.subnet.create", true); n != 1 {
		t.Fatalf("denied writes must not be audited as successes: %d", n)
	}
}
