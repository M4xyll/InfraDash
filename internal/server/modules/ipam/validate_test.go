package ipam

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/httpx"
)

func validationDetails(t *testing.T, err error) map[string]string {
	t.Helper()
	e, ok := httpx.AsError(err)
	if !ok || e.Code != httpx.CodeValidation {
		t.Fatalf("expected a validation error, got %v", err)
	}
	return e.Details
}

func TestNormalizeMAC(t *testing.T) {
	ok := map[string]string{
		"":                        "",
		"AA:BB:CC:DD:EE:FF":       "aa:bb:cc:dd:ee:ff",
		"aa-bb-cc-dd-ee-0f":       "aa:bb:cc:dd:ee:0f",
		"aabb.ccdd.eeff":          "aa:bb:cc:dd:ee:ff",
		"AABBCCDDEEFF":            "aa:bb:cc:dd:ee:ff",
		" 00:11:22:33:44:55 ":     "00:11:22:33:44:55",
		"00:11:22:33:44:55:66:77": "00:11:22:33:44:55:66:77",
		"0011223344556677":        "00:11:22:33:44:55:66:77",
	}
	for in, want := range ok {
		got, err := normalizeMAC(in)
		if err != nil || got != want {
			t.Errorf("normalizeMAC(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"aa:bb:cc", "zz:bb:cc:dd:ee:ff", "aabbccddeef", "aa:bb:cc:dd:ee:ff:00",
		"00:00:00:00:fe:80:00:00:00:00:00:00:02:00:5e:10:00:00:00:01"} {
		if _, err := normalizeMAC(in); err == nil {
			t.Errorf("normalizeMAC(%q): expected an error", in)
		}
	}
}

func TestNormalizeDNSName(t *testing.T) {
	ok := map[string]string{
		"":                   "",
		"Web-01.Example.COM": "web-01.example.com",
		"host.example.org.":  "host.example.org",
		"a":                  "a",
		"1host":              "1host",
		"xn--bcher-kva.ch":   "xn--bcher-kva.ch",
	}
	for in, want := range ok {
		got, valid := normalizeDNSName(in)
		if !valid || got != want {
			t.Errorf("normalizeDNSName(%q) = %q, %v; want %q", in, got, valid, want)
		}
	}
	bad := []string{"-host", "host-", "ho st", "host..example", "under_score.example", ".example",
		strings.Repeat("a", 64) + ".example", strings.Repeat("abcdefghi.", 26) + "abcd", "héllo.example", "a/b"}
	for _, in := range bad {
		if _, valid := normalizeDNSName(in); valid {
			t.Errorf("normalizeDNSName(%q): expected invalid", in)
		}
	}
}

func strPtr(s string) *string { return &s }
func intPtr(n int) *int       { return &n }

func TestSubnetFieldsFromCreate(t *testing.T) {
	f, p, err := subnetFieldsFromCreate(&subnetCreateRequest{
		CIDR: "192.168.10.77/24", Name: "  LAN  ", Gateway: strPtr("192.168.10.1"),
		DNSServers: []string{"1.1.1.1", "2606:4700:4700::1111", "1.1.1.1"}, Tags: []string{"Prod", "prod"},
		VLANID: intPtr(10), LocationID: strPtr(""),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if f.CIDR != "192.168.10.0/24" || p.String() != "192.168.10.0/24" || f.Name != "LAN" {
		t.Fatalf("not normalised: %+v", f)
	}
	if *f.Gateway != "192.168.10.1" || len(f.DNSServers) != 2 || len(f.Tags) != 1 || f.Tags[0] != "prod" {
		t.Fatalf("unexpected fields: %+v", f)
	}
	if f.LocationID != nil {
		t.Fatal("an empty location_id must mean none")
	}

	cases := []struct {
		in    subnetCreateRequest
		field string
	}{
		{subnetCreateRequest{}, "cidr"},
		{subnetCreateRequest{CIDR: "10.0.0.1"}, "cidr"},
		{subnetCreateRequest{CIDR: "10.0.0.0/7"}, "cidr"},
		{subnetCreateRequest{CIDR: "2001:db8::/31"}, "cidr"},
		{subnetCreateRequest{CIDR: "10.0.0.0/24", Gateway: strPtr("10.0.1.1")}, "gateway"},
		{subnetCreateRequest{CIDR: "10.0.0.0/24", Gateway: strPtr("10.0.0.0")}, "gateway"},
		{subnetCreateRequest{CIDR: "10.0.0.0/24", Gateway: strPtr("10.0.0.255")}, "gateway"},
		{subnetCreateRequest{CIDR: "10.0.0.0/24", Gateway: strPtr("2001:db8::1")}, "gateway"},
		{subnetCreateRequest{CIDR: "2001:db8::/64", Gateway: strPtr("2001:db8::")}, "gateway"},
		{subnetCreateRequest{CIDR: "10.0.0.0/24", VLANID: intPtr(0)}, "vlan_id"},
		{subnetCreateRequest{CIDR: "10.0.0.0/24", VLANID: intPtr(4095)}, "vlan_id"},
		{subnetCreateRequest{CIDR: "10.0.0.0/24", DNSServers: []string{"8.8.8.8/32"}}, "dns_servers"},
		{subnetCreateRequest{CIDR: "10.0.0.0/24", DNSServers: make([]string, 9)}, "dns_servers"},
		{subnetCreateRequest{CIDR: "10.0.0.0/24", Name: strings.Repeat("n", 129)}, "name"},
		{subnetCreateRequest{CIDR: "10.0.0.0/24", Name: "a\nb"}, "name"},
		{subnetCreateRequest{CIDR: "10.0.0.0/24", Tags: []string{"bad tag"}}, "tags"},
		{subnetCreateRequest{CIDR: "10.0.0.0/24", LocationID: strPtr("nope")}, "location_id"},
		{subnetCreateRequest{CIDR: "10.0.0.0/24", RoutedToAssetID: strPtr("nope")}, "routed_to_asset_id"},
	}
	for _, c := range cases {
		_, _, err := subnetFieldsFromCreate(&c.in)
		if _, ok := validationDetails(t, err)[c.field]; !ok {
			t.Errorf("%+v: expected an error on %q, got %v", c.in, c.field, err)
		}
	}
	// Point-to-point and host subnets accept their only addresses as gateway.
	for cidr, gw := range map[string]string{"10.0.0.0/31": "10.0.0.0", "10.0.0.7/32": "10.0.0.7", "2001:db8::/127": "2001:db8::"} {
		if _, _, err := subnetFieldsFromCreate(&subnetCreateRequest{CIDR: cidr, Gateway: strPtr(gw)}); err != nil {
			t.Errorf("%s with gateway %s: %v", cidr, gw, err)
		}
	}
}

func decodePatch[T any](t *testing.T, raw string) *T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return &v
}

func TestApplySubnetPatch(t *testing.T) {
	cur := subnetFields{
		CIDR: "10.0.0.0/24", Name: "lan", LocationID: strPtr("00000000-0000-4000-8000-000000000001"),
		VLANID: intPtr(5), Gateway: strPtr("10.0.0.1"), DNSServers: []string{"1.1.1.1"}, Tags: []string{"a"},
	}
	f, changed, err := applySubnetPatch(cur, decodePatch[subnetPatchRequest](t,
		`{"cidr":"10.0.0.9/24","location_id":null,"vlan_id":null,"gateway":"10.0.0.254","dns_servers":null,"tags":null}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if f.LocationID != nil || f.VLANID != nil || *f.Gateway != "10.0.0.254" || len(f.DNSServers) != 0 || len(f.Tags) != 0 {
		t.Fatalf("patch not applied: %+v", f)
	}
	if f.Tags == nil || f.DNSServers == nil {
		t.Fatal("cleared lists must be empty, not nil")
	}
	if f.Name != "lan" || len(changed) != 5 {
		t.Fatalf("unexpected result: %+v %v", f, changed)
	}

	for raw, field := range map[string]string{
		`{"cidr":"10.0.1.0/24"}`:    "cidr",
		`{"gateway":"10.0.1.1"}`:    "gateway",
		`{"vlan_id":5000}`:          "vlan_id",
		`{"location_id":"x"}`:       "location_id",
		`{"dns_servers":["bogus"]}`: "dns_servers",
	} {
		_, _, err := applySubnetPatch(cur, decodePatch[subnetPatchRequest](t, raw))
		if _, ok := validationDetails(t, err)[field]; !ok {
			t.Errorf("%s: expected an error on %q, got %v", raw, field, err)
		}
	}
}

func TestAddressFieldsFromCreate(t *testing.T) {
	asset := strPtr("00000000-0000-4000-8000-0000000000AA")
	until := time.Date(2030, 1, 2, 3, 4, 5, 0, time.FixedZone("x", 3600))
	f, err := addressFieldsFromCreate(&addressCreateRequest{
		Address: "::ffff:10.0.0.5", Status: "reserved", AssetID: asset, MAC: "AA-BB-CC-DD-EE-FF",
		DNSName: "Host.Example.", ReservedUntil: &until, IsPrimary: true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if f.Address != "10.0.0.5" || f.Version != 4 || f.MAC != "aa:bb:cc:dd:ee:ff" || f.DNSName != "host.example" ||
		*f.AssetID != "00000000-0000-4000-8000-0000000000aa" || f.Source != sourceManual {
		t.Fatalf("not normalised: %+v", f)
	}
	if f.ReservedUntil.Location() != time.UTC || !f.ReservedUntil.Equal(until) {
		t.Fatalf("reserved_until not in UTC: %v", f.ReservedUntil)
	}

	cases := []struct {
		in    addressCreateRequest
		field string
	}{
		{addressCreateRequest{Status: "reserved"}, "address"},
		{addressCreateRequest{Address: "10.0.0.0/24", Status: "reserved"}, "address"},
		{addressCreateRequest{Address: "10.0.0.1", Status: "used"}, "status"},
		{addressCreateRequest{Address: "10.0.0.1", Status: "assigned"}, "asset_id"},
		{addressCreateRequest{Address: "10.0.0.1", Status: "reserved", IsPrimary: true}, "is_primary"},
		{addressCreateRequest{Address: "10.0.0.1", Status: "dhcp", ReservedUntil: &until}, "reserved_until"},
		{addressCreateRequest{Address: "10.0.0.1", Status: "dhcp", MAC: "nope"}, "mac"},
		{addressCreateRequest{Address: "10.0.0.1", Status: "dhcp", DNSName: "bad_name"}, "dns_name"},
		{addressCreateRequest{Address: "10.0.0.1", Status: "dhcp", InterfaceName: strings.Repeat("e", 65)}, "interface_name"},
	}
	for _, c := range cases {
		_, err := addressFieldsFromCreate(&c.in)
		if _, ok := validationDetails(t, err)[c.field]; !ok {
			t.Errorf("%+v: expected an error on %q, got %v", c.in, c.field, err)
		}
	}
}

func TestAddressFieldsFromAllocate(t *testing.T) {
	if _, err := addressFieldsFromAllocate(&allocateRequest{Status: "reserved"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for raw, field := range map[string]string{
		`{"status":"dhcp"}`:                       "status",
		`{"status":"assigned"}`:                   "asset_id",
		`{"status":"reserved","is_primary":true}`: "is_primary",
		`{"status":"reserved","dns_name":"-x"}`:   "dns_name",
	} {
		_, err := addressFieldsFromAllocate(decodePatch[allocateRequest](t, raw))
		if _, ok := validationDetails(t, err)[field]; !ok {
			t.Errorf("%s: expected an error on %q, got %v", raw, field, err)
		}
	}
}

func TestApplyAddressPatchDiscoveredRows(t *testing.T) {
	agentRow := addressFields{Address: "10.0.0.5", Version: 4, Status: statusAssigned,
		AssetID: strPtr("00000000-0000-4000-8000-000000000001"), Source: sourceAgent}

	_, _, err := applyAddressPatch(agentRow, decodePatch[addressPatchRequest](t, `{"description":"x"}`))
	if _, ok := validationDetails(t, err)["source"]; !ok {
		t.Fatalf("editing an agent row without converting it must fail, got %v", err)
	}
	_, _, err = applyAddressPatch(agentRow, decodePatch[addressPatchRequest](t, `{"source":"proxmox"}`))
	if _, ok := validationDetails(t, err)["source"]; !ok {
		t.Fatalf("source can only become manual, got %v", err)
	}
	f, changed, err := applyAddressPatch(agentRow, decodePatch[addressPatchRequest](t, `{"source":"manual","description":"kept"}`))
	if err != nil || f.Source != sourceManual || f.Description != "kept" || len(changed) != 2 {
		t.Fatalf("conversion failed: %+v %v %v", f, changed, err)
	}
	// Manual rows accept a no-op source.
	manual := agentRow
	manual.Source = sourceManual
	if _, changed, err := applyAddressPatch(manual, decodePatch[addressPatchRequest](t, `{"source":"manual"}`)); err != nil || len(changed) != 0 {
		t.Fatalf("manual no-op: %v %v", changed, err)
	}
	_, _, err = applyAddressPatch(manual, decodePatch[addressPatchRequest](t, `{"source":"agent"}`))
	if _, ok := validationDetails(t, err)["source"]; !ok {
		t.Fatalf("a manual row cannot become discovered, got %v", err)
	}
}

func TestApplyAddressPatchDerivedFields(t *testing.T) {
	until := time.Date(2031, 5, 1, 0, 0, 0, 0, time.UTC)
	reserved := addressFields{Address: "10.0.0.5", Version: 4, Status: statusReserved, ReservedUntil: &until,
		AssetID: strPtr("00000000-0000-4000-8000-000000000001"), IsPrimary: true, Source: sourceManual}

	// Leaving "reserved" drops the reservation expiry.
	f, _, err := applyAddressPatch(reserved, decodePatch[addressPatchRequest](t, `{"status":"assigned"}`))
	if err != nil || f.ReservedUntil != nil {
		t.Fatalf("reserved_until not cleared: %+v %v", f, err)
	}
	// ...unless explicitly kept, which is invalid.
	_, _, err = applyAddressPatch(reserved, decodePatch[addressPatchRequest](t,
		`{"status":"assigned","reserved_until":"2031-05-01T00:00:00Z"}`))
	if _, ok := validationDetails(t, err)["reserved_until"]; !ok {
		t.Fatalf("expected reserved_until error, got %v", err)
	}
	// Removing the asset drops the primary flag (reserved needs no asset).
	f, _, err = applyAddressPatch(reserved, decodePatch[addressPatchRequest](t, `{"asset_id":null}`))
	if err != nil || f.IsPrimary || f.AssetID != nil {
		t.Fatalf("primary not cleared: %+v %v", f, err)
	}
	_, _, err = applyAddressPatch(reserved, decodePatch[addressPatchRequest](t, `{"asset_id":null,"is_primary":true}`))
	if _, ok := validationDetails(t, err)["is_primary"]; !ok {
		t.Fatalf("expected is_primary error, got %v", err)
	}
	// An assigned address cannot lose its asset.
	assigned := reserved
	assigned.Status, assigned.ReservedUntil = statusAssigned, nil
	_, _, err = applyAddressPatch(assigned, decodePatch[addressPatchRequest](t, `{"asset_id":null}`))
	if _, ok := validationDetails(t, err)["asset_id"]; !ok {
		t.Fatalf("expected asset_id error, got %v", err)
	}
	// Changing the address re-derives the family.
	f, _, err = applyAddressPatch(assigned, decodePatch[addressPatchRequest](t, `{"address":"2001:DB8::5"}`))
	if err != nil || f.Address != "2001:db8::5" || f.Version != 6 {
		t.Fatalf("address change: %+v %v", f, err)
	}
}
