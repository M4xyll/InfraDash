package proxmox_test

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
	"github.com/infradash/infradash/pkg/proxmox"
)

// Example_agent shows the agent flow: local node only, pinned certificate,
// full inventory plus live guest rates.
func Example_agent() {
	client, err := proxmox.New(proxmox.Options{
		BaseURL:           "https://127.0.0.1:8006",
		TokenID:           "infradash@pve!agent",
		TokenSecret:       os.Getenv("INFRADASH_PROXMOX_TOKEN_SECRET"),
		FingerprintSHA256: "AB:CD:...", // from /etc/pve/local/pve-ssl.pem
	})
	if err != nil {
		fmt.Println("config error:", err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	snap, err := proxmox.Discover(ctx, client, proxmox.DiscoverOptions{LocalOnly: true, WithDetails: true, WithGuestIPs: true})
	if err != nil {
		fmt.Println("proxmox collector failed:", err) // => guests_complete=false, storage_complete=false
		return
	}

	inv := protocol.Inventory{
		Hypervisor:      "proxmox",
		Proxmox:         &protocol.ProxmoxInfo{Version: snap.Version, ClusterID: snap.ClusterID, Node: snap.LocalNode},
		GuestsComplete:  snap.GuestsComplete,
		StorageComplete: snap.StorageComplete,
	}
	for _, g := range snap.Guests {
		inv.Guests = append(inv.Guests, g.Guest)
	}
	for _, s := range snap.Storage {
		inv.StoragePools = append(inv.StoragePools, s.Pool)
	}

	// Keep one tracker for the lifetime of the agent and feed it every tick:
	// Discover's counters on inventory ticks, LiveCounters (one API call) on
	// the others.
	rates := proxmox.NewRateTracker()
	reports := rates.Update(snap.Live, snap.CollectedAt)

	live, at, err := proxmox.LiveCounters(ctx, client, snap.ClusterID, snap.LocalNode)
	if err == nil {
		reports = rates.Update(live, at)
	}
	fmt.Println(len(inv.Guests), len(reports))
}
