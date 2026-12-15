package seed

import (
	"context"
	"fmt"
	"strings"
)

func (s *Seeder) seedLocations(ctx context.Context) error {
	for _, l := range s.P.Locations {
		var out idRef
		if err := s.post(ctx, "/locations", map[string]any{
			"name": l.Name, "kind": l.Kind, "provider": l.Provider, "address": l.Address,
			"city": l.City, "country_code": l.Country, "notes": l.Notes,
		}, &out); err != nil {
			return err
		}
		s.ids["loc:"+l.Key] = out.ID
	}
	return nil
}

// seedServers declares the servers by hand, like an operator would before
// installing agents (the agents then link to them through bound tokens).
func (s *Seeder) seedServers(ctx context.Context) error {
	for _, sv := range s.P.Servers {
		body := map[string]any{
			"kind": "server", "subtype": sv.Subtype, "location_id": s.idPtr("loc:" + sv.Location),
			"name": sv.Name, "hostname": sv.Hostname, "description": sv.Description, "tags": sv.Tags,
			"provider": sv.Provider, "os": sv.OS, "cpu_model": sv.CPUModel, "cpu_cores": sv.Threads,
			"memory_bytes": sv.MemoryBytes, "disk_bytes": sv.DiskBytes, "hypervisor": sv.Hypervisor,
			"maintenance": sv.Maintenance, "management_url": sv.ManagementURL, "attributes": sv.Attributes,
		}
		if sv.CapacityMbps > 0 {
			body["bandwidth_capacity_mbps"] = sv.CapacityMbps
		}
		if sv.MonthlyCostCents > 0 {
			body["monthly_cost_cents"], body["currency"] = sv.MonthlyCostCents, sv.Currency
		}
		var out idRef
		if err := s.post(ctx, "/assets", body, &out); err != nil {
			return fmt.Errorf("server %s: %w", sv.Name, err)
		}
		s.ids[sv.Key] = out.ID
	}
	return nil
}

// seedManualVMs declares the customer VPS/VDS of the KVM hosts (no Proxmox
// there: they only exist in InfraDash because someone entered them).
func (s *Seeder) seedManualVMs(ctx context.Context) error {
	for _, v := range s.P.VMs {
		if v.Discovered {
			continue
		}
		desc := v.Description
		if desc == "" {
			desc = "Customer " + strings.ToUpper(v.Subtype) + "."
		}
		body := map[string]any{
			"kind": "vm", "subtype": v.Subtype, "parent_id": s.idPtr(v.Parent), "name": v.Name,
			"hostname": v.Hostname, "description": desc, "tags": v.Tags, "os": v.OS,
			"cpu_cores": v.CPUs, "memory_bytes": v.MemoryBytes, "disk_bytes": v.DiskBytes,
			"bandwidth_capacity_mbps": 1000, "maintenance": v.Maintenance,
			"attributes": map[string]string{"customer": v.Customer},
		}
		if v.CostCents > 0 {
			body["monthly_cost_cents"], body["currency"] = v.CostCents, "EUR"
		}
		var out idRef
		if err := s.post(ctx, "/assets", body, &out); err != nil {
			return fmt.Errorf("vm %s: %w", v.Name, err)
		}
		s.ids[v.Key] = out.ID
	}
	return nil
}

// seedDiscoveredVMs finds the VMs the hypervisor inventories created (by
// external reference) and fills the user fields discovery never sets.
func (s *Seeder) seedDiscoveredVMs(ctx context.Context) error {
	assets, err := ListAll[apiAsset](ctx, s.C, "/assets?kind=vm")
	if err != nil {
		return err
	}
	byRef := map[string]string{}
	for _, a := range assets {
		if a.ExternalRef != nil {
			byRef[*a.ExternalRef] = a.ID
		}
	}
	var missing []string
	for _, v := range s.P.VMs {
		if !v.Discovered {
			continue
		}
		id := byRef[v.Ref]
		if id == "" {
			missing = append(missing, v.Name)
			continue
		}
		s.ids[v.Key] = id
		body := map[string]any{"tags": v.Tags, "description": v.Description, "maintenance": v.Maintenance,
			"attributes": map[string]string{"vmid": itoa(v.VMID)}}
		if err := s.patch(ctx, "/assets/"+id, body, nil); err != nil {
			return fmt.Errorf("vm %s: %w", v.Name, err)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("guests not discovered by their node's inventory: %s", strings.Join(missing, ", "))
	}
	return nil
}
