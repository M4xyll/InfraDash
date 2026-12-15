package collector

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"sort"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
)

// InventoryHash fingerprints the structure and states of an inventory: what
// exists (interfaces, addresses, filesystems, guests, containers, pools),
// their configuration and their states, but not usage numbers that change all
// the time (filesystem/pool used and total space, container status text such
// as "Up 3 hours", boot time). Two inventories with the same hash need not be
// re-sent; usage is refreshed by the periodic inventory anyway.
//
// The input is not modified: a canonical copy is built with every list
// sorted, then encoded as JSON (struct fields have a fixed order).
func InventoryHash(inv *protocol.Inventory) string {
	if inv == nil {
		return ""
	}
	c := canonicalInventory(inv)
	data, err := json.Marshal(c)
	if err != nil {
		return "" // unreachable for these plain types; "" never equals a real hash
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// canonicalInventory returns a deep copy with volatile fields zeroed and
// every list sorted.
func canonicalInventory(in *protocol.Inventory) protocol.Inventory {
	out := *in
	out.Host.BootTime = time.Time{}

	out.Interfaces = slices.Clone(in.Interfaces)
	for i := range out.Interfaces {
		out.Interfaces[i].Addresses = sortedCopy(out.Interfaces[i].Addresses)
	}
	sort.Slice(out.Interfaces, func(i, j int) bool { return out.Interfaces[i].Name < out.Interfaces[j].Name })

	out.Filesystems = slices.Clone(in.Filesystems)
	for i := range out.Filesystems {
		out.Filesystems[i].Total, out.Filesystems[i].Used = 0, 0
	}
	sort.Slice(out.Filesystems, func(i, j int) bool { return out.Filesystems[i].Mountpoint < out.Filesystems[j].Mountpoint })

	if in.Proxmox != nil {
		p := *in.Proxmox
		out.Proxmox = &p
	}

	out.Guests = slices.Clone(in.Guests)
	for i := range out.Guests {
		g := &out.Guests[i]
		g.MACAddresses = sortedCopy(g.MACAddresses)
		g.IPAddresses = sortedCopy(g.IPAddresses)
		g.Tags = sortedCopy(g.Tags)
		g.Disks = slices.Clone(g.Disks)
		sort.Slice(g.Disks, func(a, b int) bool { return g.Disks[a].Name < g.Disks[b].Name })
	}
	sort.Slice(out.Guests, func(i, j int) bool { return out.Guests[i].ExternalRef < out.Guests[j].ExternalRef })

	out.Containers = slices.Clone(in.Containers)
	for i := range out.Containers {
		out.Containers[i].Status = ""
		out.Containers[i].Ports = sortedCopy(out.Containers[i].Ports)
	}
	sort.Slice(out.Containers, func(i, j int) bool { return out.Containers[i].ExternalRef < out.Containers[j].ExternalRef })

	out.StoragePools = slices.Clone(in.StoragePools)
	for i := range out.StoragePools {
		out.StoragePools[i].Total, out.StoragePools[i].Used = 0, 0
		out.StoragePools[i].Content = sortedCopy(out.StoragePools[i].Content)
	}
	sort.Slice(out.StoragePools, func(i, j int) bool { return out.StoragePools[i].ExternalRef < out.StoragePools[j].ExternalRef })
	return out
}

// sortedCopy returns a sorted copy (nil stays nil so JSON shapes match).
func sortedCopy(s []string) []string {
	if s == nil {
		return nil
	}
	c := slices.Clone(s)
	sort.Strings(c)
	return c
}
