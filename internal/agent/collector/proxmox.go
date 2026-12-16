package collector

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/M4xyll/InfraDash/pkg/protocol"
	"github.com/M4xyll/InfraDash/pkg/proxmox"
)

// Proxmox limits. Discover bounds each per-guest call itself (2 s); the
// overall timeout caps a node with many unresponsive guest agents.
const (
	proxmoxDiscoverTimeout = 90 * time.Second
	proxmoxLiveTimeout     = 5 * time.Second
	proxmoxAPITimeout      = 10 * time.Second
)

// pveConfigDir is the Proxmox cluster filesystem mount point.
const pveConfigDir = "/etc/pve"

// pbsConfigDir is the Proxmox Backup Server configuration directory.
const pbsConfigDir = "/etc/proxmox-backup"

// DetectProxmox reports whether this host is a Proxmox VE node.
func DetectProxmox() bool {
	info, err := os.Stat(pveConfigDir)
	return err == nil && info.IsDir()
}

// DetectPBS reports whether this host is a Proxmox Backup Server. The
// configuration directory exists on every PBS install and (unlike the
// binaries) is not something a regular guest would have.
func DetectPBS() bool {
	info, err := os.Stat(pbsConfigDir)
	return err == nil && info.IsDir()
}

// proxmoxCollector queries the local node's API with a read-only token:
// a full discovery (configs, disks, IPs, storage) for inventories, and one
// cheap /cluster/resources call per tick for live guest metrics.
type proxmoxCollector struct {
	client  *proxmox.Client
	tracker *proxmox.RateTracker

	mu        sync.Mutex
	clusterID string
	node      string
	version   string
}

func newProxmoxCollector(opts proxmox.Options) (*proxmoxCollector, error) {
	c, err := proxmox.New(opts)
	if err != nil {
		return nil, err
	}
	return &proxmoxCollector{client: c, tracker: proxmox.NewRateTracker()}, nil
}

// proxmoxInventory is the Proxmox part of an inventory.
type proxmoxInventory struct {
	info            *protocol.ProxmoxInfo
	guests          []protocol.Guest
	pools           []protocol.StoragePool
	guestsComplete  bool
	storageComplete bool
	warnings        []string
}

// inventory runs a full discovery of the local node.
func (p *proxmoxCollector) inventory(ctx context.Context) (*proxmoxInventory, error) {
	ctx, cancel := context.WithTimeout(ctx, proxmoxDiscoverTimeout)
	defer cancel()
	snap, err := proxmox.Discover(ctx, p.client, proxmox.DiscoverOptions{LocalOnly: true, WithDetails: true, WithGuestIPs: true})
	if err != nil {
		return nil, explainProxmoxError(err)
	}
	p.mu.Lock()
	p.clusterID, p.node, p.version = snap.ClusterID, snap.LocalNode, snap.Version
	p.mu.Unlock()

	out := &proxmoxInventory{
		info:            &protocol.ProxmoxInfo{Version: snap.Version, ClusterID: snap.ClusterID, Node: snap.LocalNode},
		guests:          make([]protocol.Guest, 0, len(snap.Guests)),
		pools:           make([]protocol.StoragePool, 0, len(snap.Storage)),
		guestsComplete:  snap.GuestsComplete,
		storageComplete: snap.StorageComplete,
		warnings:        snap.Warnings,
	}
	for _, g := range snap.Guests {
		out.guests = append(out.guests, g.Guest)
	}
	for _, s := range snap.Storage {
		out.pools = append(out.pools, s.Pool)
	}
	if len(out.guests) > protocol.MaxGuests {
		out.guests = out.guests[:protocol.MaxGuests]
		out.guestsComplete = false
		out.warnings = append(out.warnings, fmt.Sprintf("more than %d guests: list truncated", protocol.MaxGuests))
	}
	return out, nil
}

// lastInfo returns the identity learnt by the last successful call (nil if
// none), so a failed discovery still reports the host as a Proxmox node.
func (p *proxmoxCollector) lastInfo() *protocol.ProxmoxInfo {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.clusterID == "" {
		return nil
	}
	return &protocol.ProxmoxInfo{Version: p.version, ClusterID: p.clusterID, Node: p.node}
}

// live returns guest live metrics (rates in bits/s) from one API call.
func (p *proxmoxCollector) live(ctx context.Context) ([]protocol.GuestReport, error) {
	ctx, cancel := context.WithTimeout(ctx, proxmoxLiveTimeout)
	defer cancel()
	clusterID, node, err := p.identity(ctx)
	if err != nil {
		return nil, explainProxmoxError(err)
	}
	counters, at, err := proxmox.LiveCounters(ctx, p.client, clusterID, node)
	if err != nil {
		return nil, explainProxmoxError(err)
	}
	return p.tracker.Update(counters, at), nil
}

// identity returns the cluster id and local node, resolving them with one
// /cluster/status call when no discovery has succeeded yet.
func (p *proxmoxCollector) identity(ctx context.Context) (string, string, error) {
	p.mu.Lock()
	clusterID, node := p.clusterID, p.node
	p.mu.Unlock()
	if clusterID != "" && node != "" {
		return clusterID, node, nil
	}
	status, err := p.client.ClusterStatus(ctx)
	if err != nil {
		return "", "", err
	}
	var clusterName string
	for _, e := range status {
		switch {
		case e.Type == "cluster":
			clusterName = e.Name
		case e.Type == "node" && e.Local:
			node = e.Name
		}
	}
	if node == "" {
		return "", "", errors.New("proxmox: the API did not report a local node")
	}
	clusterID = protocol.ProxmoxClusterID(clusterName, node)
	p.mu.Lock()
	if p.clusterID == "" {
		p.clusterID, p.node = clusterID, node
	}
	p.mu.Unlock()
	return clusterID, node, nil
}

func (p *proxmoxCollector) close() { p.client.CloseIdleConnections() }

// explainProxmoxError adds the remedy to a pinned-certificate mismatch: the
// installers pin the certificate pveproxy serves when they run, so a renewed
// (ACME) or replaced certificate needs a re-pin, which a re-run of the
// installer does without a new enrollment token.
func explainProxmoxError(err error) error {
	if errors.Is(err, proxmox.ErrFingerprintMismatch) {
		return fmt.Errorf("%w (the node certificate changed, e.g. renewed: re-run the installer to pin the new one)", err)
	}
	return err
}
