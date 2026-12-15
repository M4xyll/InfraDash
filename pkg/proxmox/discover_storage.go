package proxmox

import (
	"context"
	"fmt"
	"sort"

	"github.com/infradash/infradash/pkg/protocol"
)

// storageIndex remembers which storages are shared so guest disks can point at
// the right pool reference.
type storageIndex struct {
	byNode map[string]map[string]bool // node -> storage id -> shared
	any    map[string]bool            // storage id -> shared (as seen on any node)
}

func newStorageIndex() storageIndex {
	return storageIndex{byNode: map[string]map[string]bool{}, any: map[string]bool{}}
}

func (ix storageIndex) add(node, storage string, shared bool) {
	if ix.byNode[node] == nil {
		ix.byNode[node] = map[string]bool{}
	}
	ix.byNode[node][storage] = shared
	ix.any[storage] = ix.any[storage] || shared
}

// ref returns the pool reference of a storage used by a guest on node. Storage
// ids are cluster-wide, so a storage not listed for node (its listing failed)
// falls back to what other nodes reported, then to "local".
func (ix storageIndex) ref(clusterID, node, storage string) string {
	shared, ok := ix.byNode[node][storage]
	if !ok {
		shared = ix.any[storage]
	}
	return protocol.ProxmoxStorageRef(clusterID, node, storage, shared)
}

// storageResult is the outcome of collectStorage.
type storageResult struct {
	pools    []NodeStorage
	complete bool
	warnings []string
	index    storageIndex
}

// collectStorage lists the storage of every online node in nodes. Shared
// storages are reported once (Node "") using the first node where they are
// active; nodes that are offline or fail make the result incomplete.
func collectStorage(ctx context.Context, c *Client, clusterID string, nodes []NodeSnapshot) storageResult {
	res := storageResult{pools: []NodeStorage{}, complete: true, index: newStorageIndex()}
	shared := map[string]*sharedCandidate{}
	for _, n := range nodes {
		if !n.Online {
			res.complete = false
			res.warnings = append(res.warnings, fmt.Sprintf("storage of node %s not collected: node is offline", n.Name))
			continue
		}
		list, err := c.NodeStorage(ctx, n.Name)
		if err != nil {
			res.complete = false
			res.warnings = append(res.warnings, fmt.Sprintf("storage of node %s not collected: %v", n.Name, err))
			continue
		}
		for _, s := range list {
			res.index.add(n.Name, s.Storage, s.Shared)
			if s.Shared {
				mergeShared(shared, s)
				continue
			}
			res.pools = append(res.pools, NodeStorage{Node: n.Name, Pool: storagePool(clusterID, n.Name, s)})
		}
	}
	for _, id := range sortedKeys(shared) {
		res.pools = append(res.pools, NodeStorage{Pool: storagePool(clusterID, "", shared[id].status)})
	}
	sort.SliceStable(res.pools, func(i, j int) bool { return res.pools[i].Pool.ExternalRef < res.pools[j].Pool.ExternalRef })
	return res
}

// sharedCandidate is the instance of a shared storage chosen for reporting.
type sharedCandidate struct {
	status  StorageStatus
	enabled bool
}

// mergeShared keeps the first active instance of a shared storage (inactive
// instances report zero capacity) and marks it enabled if any node has it enabled.
func mergeShared(m map[string]*sharedCandidate, s StorageStatus) {
	cur, ok := m[s.Storage]
	if !ok {
		m[s.Storage] = &sharedCandidate{status: s, enabled: s.Enabled}
		return
	}
	if !cur.status.Active && s.Active {
		cur.status = s
	}
	cur.enabled = cur.enabled || s.Enabled
	cur.status.Enabled = cur.enabled
}

// storagePool converts a storage status into a protocol pool.
func storagePool(clusterID, node string, s StorageStatus) protocol.StoragePool {
	return protocol.StoragePool{
		ExternalRef: protocol.ProxmoxStorageRef(clusterID, node, s.Storage, s.Shared),
		Name:        s.Storage,
		Type:        StoragePoolType(s.Type),
		Total:       s.Total,
		Used:        s.Used,
		Shared:      s.Shared,
		Enabled:     s.Enabled,
		Content:     cloneStrings(s.Content),
	}
}
