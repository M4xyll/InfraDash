package proxmox

import (
	"context"
	"fmt"
	"math"
	"sync"

	"github.com/infradash/infradash/pkg/protocol"
)

// collectGuests builds protocol guests from resources, fetching configs and IPs
// concurrently when requested. Per-guest failures keep the guest with the
// details available from /cluster/resources. Guests of offline nodes get no
// per-guest calls: they could only time out. allDetails reports whether every
// guest config (hence every disk) was read.
func collectGuests(ctx context.Context, c *Client, clusterID string, guests []Resource,
	idx storageIndex, offline map[string]bool, opts DiscoverOptions) (out []NodeGuest, warnings []string, allDetails bool) {
	out = make([]NodeGuest, len(guests))
	issues := &guestIssues{}
	build := func(i int) {
		r := guests[i]
		o := opts
		if offline[r.Node] {
			o.WithDetails, o.WithGuestIPs = false, false
			issues.detailsSkipped()
		}
		out[i] = NodeGuest{Node: r.Node, Guest: buildGuest(ctx, c, clusterID, r, idx, o, issues)}
	}

	if !opts.WithDetails && !opts.WithGuestIPs {
		for i := range guests {
			build(i) // no network call: no need for workers
		}
		return out, issues.warnings(), false
	}

	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < min(opts.Concurrency, len(guests)); w++ {
		wg.Go(func() {
			for i := range jobs {
				build(i)
			}
		})
	}
	for i := range guests {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return out, issues.warnings(), opts.WithDetails && issues.allDetails()
}

// buildGuest assembles one guest.
func buildGuest(ctx context.Context, c *Client, clusterID string, r Resource, idx storageIndex,
	opts DiscoverOptions, issues *guestIssues) protocol.Guest {
	g := baseGuest(clusterID, r)

	var cfg *GuestConfig
	if opts.WithDetails {
		cctx, cancel := context.WithTimeout(ctx, opts.PerGuestTimeout)
		var err error
		cfg, err = fetchGuestConfig(cctx, c, r)
		cancel()
		if err != nil {
			issues.configFailed(g.ExternalRef, err)
		} else {
			applyGuestConfig(&g, cfg, clusterID, r.Node, idx)
		}
	}

	if opts.WithGuestIPs && wantsGuestIPs(r, g, cfg) {
		ictx, cancel := context.WithTimeout(ctx, opts.PerGuestTimeout)
		ifaces, err := fetchGuestInterfaces(ictx, c, r)
		cancel()
		if err != nil {
			issues.ipFailed(err)
		} else {
			g.IPAddresses = GuestIPAddresses(ifaces)
		}
	}

	if g.Name == "" {
		g.Name = defaultGuestName(r.Type, r.VMID)
	}
	return g
}

// baseGuest maps the always-available resource fields. Slices are non-nil so
// they serialize as [] (the protocol never uses null lists).
func baseGuest(clusterID string, r Resource) protocol.Guest {
	return protocol.Guest{
		ExternalRef:  protocol.ProxmoxGuestRef(clusterID, r.Type, r.VMID),
		Type:         r.Type,
		VMID:         r.VMID,
		Name:         r.Name,
		State:        r.Status,
		CPUs:         vcpus(r.MaxCPU),
		MemoryMax:    r.MaxMem,
		DiskMax:      r.MaxDisk,
		MACAddresses: []string{},
		IPAddresses:  []string{},
		Tags:         cloneStrings(r.Tags),
		Template:     r.Template,
		Disks:        []protocol.GuestDisk{},
	}
}

// applyGuestConfig enriches g with its configuration. Values measured by
// Proxmox (resources) win over configured ones when both exist.
func applyGuestConfig(g *protocol.Guest, cfg *GuestConfig, clusterID, node string, idx storageIndex) {
	if g.Name == "" {
		g.Name = cfg.Name
	}
	if g.CPUs == 0 {
		g.CPUs = cfg.CPUs()
	}
	if g.MemoryMax == 0 {
		g.MemoryMax = cfg.MemoryBytes
	}
	g.OSType = cfg.OSType
	if len(g.Tags) == 0 {
		g.Tags = cloneStrings(cfg.Tags)
	}
	g.Template = g.Template || cfg.Template
	for _, n := range cfg.Nets {
		g.MACAddresses = appendUnique(g.MACAddresses, n.MAC)
		if n.MAC != "" {
			g.NICs = append(g.NICs, protocol.GuestNIC{Name: n.Key, MAC: n.MAC, Bridge: n.Bridge})
		}
	}
	var total uint64
	for _, d := range cfg.Disks {
		total += d.SizeBytes
		if d.Storage == "" {
			continue // host paths (pass-through, bind mounts) belong to no pool
		}
		g.Disks = append(g.Disks, protocol.GuestDisk{
			ExternalRef: protocol.ProxmoxDiskRef(clusterID, d.Volume),
			StorageRef:  idx.ref(clusterID, node, d.Storage),
			Name:        d.Key,
			Volume:      d.Volume,
			SizeBytes:   d.SizeBytes,
		})
	}
	if total > 0 {
		// /cluster/resources only reports the boot disk of a VM.
		g.DiskMax = total
	}
}

// wantsGuestIPs skips calls that cannot succeed: stopped guests, templates and
// VMs whose config disables the guest agent.
func wantsGuestIPs(r Resource, g protocol.Guest, cfg *GuestConfig) bool {
	if r.Status != "running" || g.Template {
		return false
	}
	return r.Type != GuestTypeQemu || cfg == nil || cfg.Agent
}

func fetchGuestConfig(ctx context.Context, c *Client, r Resource) (*GuestConfig, error) {
	if r.Type == GuestTypeQemu {
		return c.QemuConfig(ctx, r.Node, r.VMID)
	}
	return c.LXCConfig(ctx, r.Node, r.VMID)
}

func fetchGuestInterfaces(ctx context.Context, c *Client, r Resource) ([]GuestInterface, error) {
	if r.Type == GuestTypeQemu {
		return c.QemuAgentInterfaces(ctx, r.Node, r.VMID)
	}
	return c.LXCInterfaces(ctx, r.Node, r.VMID)
}

// vcpus rounds a (possibly fractional) CPU count up.
func vcpus(maxCPU float64) int {
	if maxCPU <= 0 || math.IsNaN(maxCPU) || maxCPU > 1<<20 {
		return 0
	}
	return int(math.Ceil(maxCPU))
}

// defaultGuestName mirrors the Proxmox GUI labels for unnamed guests.
func defaultGuestName(guestType string, vmid int) string {
	if guestType == GuestTypeLXC {
		return fmt.Sprintf("CT %d", vmid)
	}
	return fmt.Sprintf("VM %d", vmid)
}

// maxConfigWarnings bounds the per-guest warnings of one discovery.
const maxConfigWarnings = 10

// guestIssues aggregates per-guest failures from concurrent workers. Guest
// agent failures are expected (agent not installed) and summarized in one line.
type guestIssues struct {
	mu             sync.Mutex
	configErrors   []string
	configFailures int
	skipped        int // guests of offline nodes (no config read)
	ipFailures     int
	lastIPError    string
}

func (gi *guestIssues) detailsSkipped() {
	gi.mu.Lock()
	defer gi.mu.Unlock()
	gi.skipped++
}

// allDetails reports whether no guest config was missed.
func (gi *guestIssues) allDetails() bool {
	gi.mu.Lock()
	defer gi.mu.Unlock()
	return gi.configFailures == 0 && gi.skipped == 0
}

func (gi *guestIssues) configFailed(ref string, err error) {
	gi.mu.Lock()
	defer gi.mu.Unlock()
	gi.configFailures++
	if len(gi.configErrors) < maxConfigWarnings {
		gi.configErrors = append(gi.configErrors, fmt.Sprintf("config of %s not collected: %v", ref, err))
	}
}

func (gi *guestIssues) ipFailed(err error) {
	gi.mu.Lock()
	defer gi.mu.Unlock()
	gi.ipFailures++
	gi.lastIPError = err.Error()
}

func (gi *guestIssues) warnings() []string {
	gi.mu.Lock()
	defer gi.mu.Unlock()
	out := append([]string{}, gi.configErrors...)
	if extra := gi.configFailures - len(gi.configErrors); extra > 0 {
		out = append(out, fmt.Sprintf("config of %d more guest(s) not collected", extra))
	}
	if gi.ipFailures > 0 {
		out = append(out, fmt.Sprintf("IP addresses of %d guest(s) not collected (last error: %s)", gi.ipFailures, gi.lastIPError))
	}
	return out
}
