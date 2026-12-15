package seed

import (
	"context"
	"fmt"
)

func (s *Seeder) seedSubnets(ctx context.Context) error {
	for _, sn := range s.P.Subnets {
		body := map[string]any{
			"cidr": sn.CIDR, "name": sn.Name, "description": sn.Description, "location_id": s.idPtr("loc:" + sn.Location),
			"routed_to_asset_id": s.idPtr(sn.RoutedTo), "dns_servers": nonNilStrings(sn.DNS),
			"is_public": sn.Public, "tags": nonNilStrings(sn.Tags),
		}
		if sn.VLAN > 0 {
			body["vlan_id"] = sn.VLAN
		}
		if sn.Gateway != "" {
			body["gateway"] = sn.Gateway
		}
		var out idRef
		if err := s.post(ctx, "/ipam/subnets", body, &out); err != nil {
			return fmt.Errorf("subnet %s: %w", sn.CIDR, err)
		}
		s.ids["subnet:"+sn.Key] = out.ID
	}
	return nil
}

// seedAddresses records the manual rows: server interfaces, VIPs,
// reservations and DHCP leases. Agent-reported rows appear with the
// inventories; customer addresses are allocated once those are known.
func (s *Seeder) seedAddresses(ctx context.Context) error {
	for _, a := range s.P.Addresses {
		if a.Source != SourceManual || a.Allocate {
			continue
		}
		body := map[string]any{
			"address": a.IP, "status": a.Status, "asset_id": s.idPtr(a.Asset), "interface_name": a.Iface,
			"is_primary": a.Primary, "dns_name": a.DNSName, "mac": a.MAC, "description": a.Description,
			"reserved_until": reservedUntil(a, s.Now),
		}
		if err := s.post(ctx, "/ipam/addresses", body, nil); err != nil {
			return fmt.Errorf("address %s: %w", a.IP, err)
		}
	}
	return nil
}

// seedAllocations takes the customer addresses with the allocate endpoint
// (next free address of the subnet), after the inventories recorded the
// discovered ones so both never collide.
func (s *Seeder) seedAllocations(ctx context.Context) error {
	for _, a := range s.P.Addresses {
		if !a.Allocate {
			continue
		}
		var out apiAddress
		if err := s.post(ctx, "/ipam/subnets/"+s.id("subnet:"+a.Subnet)+"/allocate", map[string]any{
			"status": a.Status, "asset_id": s.idPtr(a.Asset), "description": a.Description,
			"dns_name": a.DNSName, "is_primary": a.Primary,
		}, &out); err != nil {
			return fmt.Errorf("allocate for %s: %w", a.Asset, err)
		}
		if out.Address != a.IP {
			s.Log("  note: %s got %s from the allocator (plan expected %s)", nameOf(a.Asset), out.Address, a.IP)
		}
	}
	return nil
}
