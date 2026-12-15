package collector

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
)

// maxWarningsLogged bounds how many Proxmox discovery warnings are quoted.
const maxWarningsLogged = 3

// InventorySample is a full inventory with its change fingerprint.
type InventorySample struct {
	At        time.Time
	Inventory *protocol.Inventory
	Hash      string // InventoryHash(Inventory)
	Statuses  []Status
}

// storageOutcome is how one storage source contributes to storage_complete.
type storageOutcome int

const (
	storageNotApplicable storageOutcome = iota // source absent from this host
	storageIncomplete                          // present but failed, disabled or partial
	storageComplete
)

// Inventory collects the full inventory. Optional collectors run
// concurrently with the host part. It never fails: a failing source yields
// its *_complete=false flag and a failed status.
func (c *Collector) Inventory(ctx context.Context, t Toggles) *InventorySample {
	inv := &protocol.Inventory{
		Interfaces: []protocol.NetInterface{}, Filesystems: []protocol.Filesystem{},
		Guests: []protocol.Guest{}, Containers: []protocol.Container{}, StoragePools: []protocol.StoragePool{},
	}
	st := &statusSet{}
	var (
		wg                     sync.WaitGroup
		pve                    *proxmoxInventory
		pveOutcome, zfsOutcome storageOutcome
		zpools                 []protocol.StoragePool
	)
	wg.Go(func() { inv.Containers, inv.ContainersComplete = c.inventoryDocker(ctx, t, st) })
	wg.Go(func() { pve, pveOutcome = c.inventoryProxmox(ctx, t, st) })
	wg.Go(func() { zpools, zfsOutcome = c.inventoryZFS(ctx, st) })
	c.inventoryHost(ctx, inv, st)
	wg.Wait()

	if pve != nil {
		inv.Hypervisor, inv.Proxmox = "proxmox", pve.info
		inv.Guests, inv.GuestsComplete = pve.guests, pve.guestsComplete
		inv.StoragePools = append(inv.StoragePools, pve.pools...)
	} else if c.proxmox != nil && t.Proxmox {
		if info := c.proxmox.lastInfo(); info != nil { // discovery failed: still a PVE node
			inv.Hypervisor, inv.Proxmox = "proxmox", info
		}
	}
	inv.StoragePools = append(inv.StoragePools, zpools...)
	inv.StorageComplete = combineStorage(pveOutcome, zfsOutcome)
	if len(inv.StoragePools) > protocol.MaxStoragePools {
		inv.StoragePools, inv.StorageComplete = inv.StoragePools[:protocol.MaxStoragePools], false
	}
	sortInventory(inv)
	return &InventorySample{At: c.now().UTC(), Inventory: inv, Hash: InventoryHash(inv), Statuses: st.sorted()}
}

// combineStorage: storage_complete is true only when at least one source
// ran and none of the applicable ones is incomplete; otherwise the server
// must not delete pools it cannot see.
func combineStorage(outcomes ...storageOutcome) bool {
	ran := false
	for _, o := range outcomes {
		switch o {
		case storageIncomplete:
			return false
		case storageComplete:
			ran = true
		}
	}
	return ran
}

// inventoryHost fills host facts, interfaces and filesystems.
func (c *Collector) inventoryHost(ctx context.Context, inv *protocol.Inventory, st *statusSet) {
	c.run(st, NameHost, func() (string, error) {
		h, err := c.host.info(ctx)
		inv.Host = h
		return h.Hostname, err
	})
	c.run(st, NameNetwork, func() (string, error) {
		ifs, err := c.net.interfaces(ctx)
		inv.Interfaces = ifs
		return fmt.Sprintf("%d interfaces", len(ifs)), err
	})
	c.run(st, NameFilesystems, func() (string, error) {
		fss, err := c.fs.list(ctx, true)
		inv.Filesystems = fss
		return fmt.Sprintf("%d filesystems", len(fss)), err
	})
}

// inventoryDocker returns the containers and containers_complete.
func (c *Collector) inventoryDocker(ctx context.Context, t Toggles, st *statusSet) ([]protocol.Container, bool) {
	if !c.dockerUsable(t, st) {
		return []protocol.Container{}, false
	}
	var (
		list      = []protocol.Container{}
		truncated bool
	)
	ok := c.run(st, NameDocker, func() (string, error) {
		var err error
		list, truncated, err = c.docker.containers(ctx)
		if truncated {
			return fmt.Sprintf("%d containers (truncated)", len(list)), nil
		}
		return fmt.Sprintf("%d containers", len(list)), err
	})
	return list, ok && !truncated
}

// inventoryProxmox runs the discovery and reports its storage outcome.
func (c *Collector) inventoryProxmox(ctx context.Context, t Toggles, st *statusSet) (*proxmoxInventory, storageOutcome) {
	if !c.proxmoxUsable(t, st) {
		if c.proxmoxApplicable {
			return nil, storageIncomplete
		}
		return nil, storageNotApplicable
	}
	var res *proxmoxInventory
	ok := c.run(st, NameProxmox, func() (string, error) {
		var err error
		res, err = c.proxmox.inventory(ctx)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("node %s, cluster %s, %d guests, %d storages", res.info.Node, res.info.ClusterID, len(res.guests), len(res.pools)), nil
	})
	if !ok || res == nil {
		return nil, storageIncomplete
	}
	c.logProxmoxWarnings(res.warnings)
	if !res.storageComplete {
		return res, storageIncomplete
	}
	return res, storageComplete
}

// logProxmoxWarnings reports non-fatal discovery problems, rate-limited.
func (c *Collector) logProxmoxWarnings(warnings []string) {
	const key = "proxmox-discovery"
	if len(warnings) == 0 {
		c.problems.success(key)
		return
	}
	quoted := warnings[:min(len(warnings), maxWarningsLogged)]
	msg := fmt.Sprintf("%d warning(s): %s", len(warnings), strings.Join(quoted, "; "))
	c.problems.failure(key, errors.New(sanitizeText(msg, 1024)))
}

// inventoryZFS lists zpools when ZFS is available.
func (c *Collector) inventoryZFS(ctx context.Context, st *statusSet) ([]protocol.StoragePool, storageOutcome) {
	if c.zfs == nil {
		st.add(NameZFS, StateUnavailable, "zpool or /dev/zfs not found")
		return nil, storageNotApplicable
	}
	var pools []protocol.StoragePool
	ok := c.run(st, NameZFS, func() (string, error) {
		var err error
		pools, err = c.zfs.pools(ctx)
		return fmt.Sprintf("%d pools", len(pools)), err
	})
	if !ok {
		return nil, storageIncomplete
	}
	return pools, storageComplete
}

// sortInventory orders every list so payloads (and hashes) are stable.
func sortInventory(inv *protocol.Inventory) {
	sort.Slice(inv.Guests, func(i, j int) bool { return inv.Guests[i].ExternalRef < inv.Guests[j].ExternalRef })
	sort.Slice(inv.Containers, func(i, j int) bool { return inv.Containers[i].ExternalRef < inv.Containers[j].ExternalRef })
	sort.Slice(inv.StoragePools, func(i, j int) bool { return inv.StoragePools[i].ExternalRef < inv.StoragePools[j].ExternalRef })
	inv.StoragePools = slices.CompactFunc(inv.StoragePools, func(a, b protocol.StoragePool) bool { return a.ExternalRef == b.ExternalRef })
}
