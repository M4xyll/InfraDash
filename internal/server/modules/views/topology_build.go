package views

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/infradash/infradash/internal/server/events"
)

// liveLookup returns the latest non-stale live sample of an asset.
type liveLookup func(assetID string) (events.LiveMetrics, bool)

// nodeTypeRank orders nodes (and decides the containment hierarchy depth).
var nodeTypeRank = map[string]int{
	nodeInternet: 0, nodeLocation: 1, nodeServer: 2, nodeVM: 3, nodeContainer: 4,
	nodeBackupTarget: 5, nodeStoragePool: 6,
}

// edgeTypeRank orders edges.
var edgeTypeRank = map[string]int{
	edgeUplink: 0, edgeContains: 1, edgeHosts: 2, edgeBackup: 3, edgeStorage: 4,
}

func topoNodeID(typ, id string) string { return typ + ":" + id }

func topoEdgeID(typ, source, target string) string { return typ + ":" + source + "->" + target }

// graphBuilder accumulates nodes and edges; see buildGraph.
type graphBuilder struct {
	opts  graphOptions
	live  liveLookup
	nodes []TopoNode
	edges []TopoEdge
	// node ids present in the graph, by referenced row id (asset/location/target).
	assetNodes    map[string]string
	locationNodes map[string]string
	targetNodes   map[string]string
	edgeSeen      map[string]bool
}

// buildGraph assembles the topology graph from rows loaded in a few set-based
// queries. It is pure (given the live lookup) and deterministic: nodes and
// edges are sorted, so the output only depends on the input.
//
// Containment: location ⊃ server ⊃ vm ⊃ container (parent field + contains /
// hosts edges); servers without a location hang from the internet node only.
// With a location filter, only the servers of that location (and what they
// host) are kept; backup targets are kept when they are in that location or
// receive backups from a kept asset.
func buildGraph(in graphInput, opts graphOptions, live liveLookup, now time.Time) TopologyGraph {
	if live == nil {
		live = func(string) (events.LiveMetrics, bool) { return events.LiveMetrics{}, false }
	}
	b := &graphBuilder{
		opts:          opts,
		live:          live,
		nodes:         make([]TopoNode, 0, 1+len(in.Locations)+len(in.Assets)+len(in.BackupTargets)+len(in.Pools)),
		edges:         make([]TopoEdge, 0, 2*len(in.Assets)+len(in.BackupLinks)+len(in.Pools)+len(in.PoolLinks)),
		assetNodes:    make(map[string]string, len(in.Assets)),
		locationNodes: make(map[string]string, len(in.Locations)),
		targetNodes:   map[string]string{},
		edgeSeen:      map[string]bool{},
	}
	b.nodes = append(b.nodes, TopoNode{ID: internetID, Type: nodeInternet, Label: "Internet"})

	servers, vms, containers := splitByKind(in.Assets)
	b.addLocations(in.Locations, servers)
	b.addServers(servers)
	b.addChildren(vms, func(parentType string) bool { return parentType == nodeServer })
	if opts.Containers {
		b.addChildren(containers, func(parentType string) bool {
			return parentType == nodeServer || parentType == nodeVM
		})
	}
	if opts.Backups {
		b.addBackups(in.BackupTargets, in.BackupLinks)
	}
	if opts.Storage {
		b.addPools(in.Pools, in.PoolLinks)
	}
	return TopologyGraph{Nodes: sortNodes(b.nodes), Edges: sortEdges(b.edges), GeneratedAt: now.UTC()}
}

func splitByKind(assets []graphAsset) (servers, vms, containers []graphAsset) {
	for _, a := range assets {
		switch a.Kind {
		case nodeServer:
			servers = append(servers, a)
		case nodeVM:
			vms = append(vms, a)
		case nodeContainer:
			containers = append(containers, a)
		}
	}
	return servers, vms, containers
}

// serverIncluded applies the location filter to a server.
func (b *graphBuilder) serverIncluded(s graphAsset) bool {
	return b.opts.LocationID == "" || (s.LocationID != nil && *s.LocationID == b.opts.LocationID)
}

func (b *graphBuilder) addLocations(locations []graphLocation, servers []graphAsset) {
	counts := map[string]int{}
	for _, s := range servers {
		if s.LocationID != nil && b.serverIncluded(s) {
			counts[*s.LocationID]++
		}
	}
	for _, l := range locations {
		if b.opts.LocationID != "" && l.ID != b.opts.LocationID {
			continue
		}
		id := topoNodeID(nodeLocation, l.ID)
		b.locationNodes[l.ID] = id
		b.nodes = append(b.nodes, TopoNode{
			ID: id, Type: nodeLocation, RefID: ptr(l.ID), Label: l.Name,
			Sublabel: locationSublabel(l),
			Data:     TopoNodeData{Subtype: ptr(l.Kind), ChildrenCount: ptr(counts[l.ID])},
		})
	}
}

func (b *graphBuilder) addServers(servers []graphAsset) {
	for _, s := range servers {
		if !b.serverIncluded(s) {
			continue
		}
		var parent *string
		if s.LocationID != nil {
			if locNode, ok := b.locationNodes[*s.LocationID]; ok {
				parent = ptr(locNode)
			}
		}
		id, traffic := b.addAsset(s, parent)
		b.addEdge(edgeUplink, internetID, id, traffic)
		if parent != nil {
			b.addEdge(edgeContains, *parent, id, TopoEdgeData{})
		}
	}
}

// addChildren adds hosted assets whose parent is already in the graph and of
// an accepted type; hosts edges carry the child's own traffic when known.
func (b *graphBuilder) addChildren(children []graphAsset, acceptParent func(parentType string) bool) {
	for _, c := range children {
		if c.ParentID == nil {
			continue
		}
		parentNode, ok := b.assetNodes[*c.ParentID]
		if !ok || !acceptParent(nodeTypeOf(parentNode)) {
			continue
		}
		id, traffic := b.addAsset(c, ptr(parentNode))
		b.addEdge(edgeHosts, parentNode, id, traffic)
	}
}

// addAsset appends the node of an asset and returns its id and its live
// traffic (for the edge linking it to its parent).
func (b *graphBuilder) addAsset(a graphAsset, parent *string) (string, TopoEdgeData) {
	id := topoNodeID(a.Kind, a.ID)
	b.assetNodes[a.ID] = id
	data := b.assetData(a)
	b.nodes = append(b.nodes, TopoNode{
		ID: id, Type: a.Kind, RefID: ptr(a.ID), Label: a.Name, Sublabel: assetSublabel(a),
		Status: ptr(a.Status), Parent: parent, Data: data,
	})
	return id, TopoEdgeData{RxBps: copyPtr(data.RxBps), TxBps: copyPtr(data.TxBps)}
}

func (b *graphBuilder) assetData(a graphAsset) TopoNodeData {
	tags := a.Tags
	if tags == nil {
		tags = []string{}
	}
	d := TopoNodeData{
		Subtype:       ptr(a.Subtype),
		PrimaryIP:     copyPtr(a.PrimaryIP),
		CapacityMbps:  copyPtr(a.CapacityMbps),
		ChildrenCount: ptr(a.ChildrenCount),
		AgentOnline:   copyPtr(a.AgentOnline),
		Tags:          tags,
	}
	sample, ok := b.live(a.ID)
	if !ok {
		return d
	}
	d.RxBps, d.TxBps = copyPtr(sample.NetRxBps), copyPtr(sample.NetTxBps)
	if sample.CPUPct != nil {
		d.CPUPct = ptr(round2(*sample.CPUPct))
	}
	if sample.MemUsed != nil && sample.MemTotal != nil && *sample.MemTotal > 0 {
		d.MemPct = ptr(percent(float64(*sample.MemUsed), float64(*sample.MemTotal)))
	}
	if a.CapacityMbps != nil && *a.CapacityMbps > 0 && (d.RxBps != nil || d.TxBps != nil) {
		d.UsagePct = ptr(bandwidthUsagePct(deref(d.RxBps), deref(d.TxBps), *a.CapacityMbps))
	}
	return d
}

func (b *graphBuilder) addBackups(targets []graphBackupTarget, links []graphBackupLink) {
	linked := map[string]bool{}
	for _, l := range links {
		if _, ok := b.assetNodes[l.AssetID]; ok {
			linked[l.TargetID] = true
		}
	}
	for _, t := range targets {
		inLocation := t.LocationID != nil && *t.LocationID == b.opts.LocationID
		if b.opts.LocationID != "" && !inLocation && !linked[t.ID] {
			continue
		}
		id := topoNodeID(nodeBackupTarget, t.ID)
		b.targetNodes[t.ID] = id
		node := TopoNode{
			ID: id, Type: nodeBackupTarget, RefID: ptr(t.ID), Label: t.Name,
			Sublabel: joinNonEmpty(" · ", t.Type, t.Provider),
			Data:     TopoNodeData{Subtype: ptr(t.Type)},
		}
		if t.TotalBytes > 0 {
			node.Data.UsagePct = ptr(percent(float64(t.UsedBytes), float64(t.TotalBytes)))
		}
		if t.LocationID != nil {
			if locNode, ok := b.locationNodes[*t.LocationID]; ok {
				node.Parent = ptr(locNode)
			}
		}
		b.nodes = append(b.nodes, node)
	}
	for _, l := range links {
		source, okA := b.assetNodes[l.AssetID]
		target, okT := b.targetNodes[l.TargetID]
		if okA && okT {
			b.addEdge(edgeBackup, source, target, TopoEdgeData{})
		}
	}
}

func (b *graphBuilder) addPools(pools []graphPool, links []graphPoolLink) {
	consumers := map[string][]string{} // pool id → consuming asset nodes kept in the graph
	for _, l := range links {
		if node, ok := b.assetNodes[l.AssetID]; ok {
			consumers[l.PoolID] = append(consumers[l.PoolID], node)
		}
	}
	for _, p := range pools {
		var parent *string
		if p.AssetID != nil {
			host, ok := b.assetNodes[*p.AssetID]
			if !ok {
				continue
			}
			parent = ptr(host)
		} else {
			// Hostless pools follow the backup target rules: kept when in the
			// filtered location or used by a kept asset, grouped by location.
			inLocation := p.LocationID != nil && *p.LocationID == b.opts.LocationID
			if b.opts.LocationID != "" && !inLocation && len(consumers[p.ID]) == 0 {
				continue
			}
			if p.LocationID != nil {
				if locNode, ok := b.locationNodes[*p.LocationID]; ok {
					parent = ptr(locNode)
				}
			}
		}
		id := topoNodeID(nodeStoragePool, p.ID)
		node := TopoNode{
			ID: id, Type: nodeStoragePool, RefID: ptr(p.ID), Label: p.Name, Sublabel: p.Type,
			Parent: parent, Data: TopoNodeData{Subtype: ptr(p.Type)},
		}
		if p.TotalBytes > 0 {
			node.Data.UsagePct = ptr(percent(float64(p.UsedBytes), float64(p.TotalBytes)))
		}
		b.nodes = append(b.nodes, node)
		if p.AssetID != nil {
			b.addEdge(edgeStorage, *parent, id, TopoEdgeData{})
			continue
		}
		for _, consumer := range consumers[p.ID] {
			b.addEdge(edgeStorage, consumer, id, TopoEdgeData{})
		}
	}
}

// addEdge appends an edge once per (type, source, target): several backup
// jobs between the same asset and target collapse into one edge.
func (b *graphBuilder) addEdge(typ, source, target string, data TopoEdgeData) {
	id := topoEdgeID(typ, source, target)
	if b.edgeSeen[id] {
		return
	}
	b.edgeSeen[id] = true
	b.edges = append(b.edges, TopoEdge{ID: id, Source: source, Target: target, Type: typ, Data: data})
}

// nodeTypeOf extracts the type prefix of a "<type>:<uuid>" node id.
func nodeTypeOf(nodeID string) string {
	typ, _, _ := strings.Cut(nodeID, ":")
	return typ
}

func assetSublabel(a graphAsset) string {
	if a.Kind == nodeContainer && a.Image != "" {
		return a.Image
	}
	if a.PrimaryIP != nil && *a.PrimaryIP != "" {
		return *a.PrimaryIP
	}
	if a.Hostname != "" {
		return a.Hostname
	}
	return a.Subtype
}

func locationSublabel(l graphLocation) string {
	if s := joinNonEmpty(", ", l.City, l.CountryCode); s != "" {
		return s
	}
	return l.Kind
}

func sortNodes(nodes []TopoNode) []TopoNode {
	type keyed struct {
		rank  int
		label string
		node  TopoNode
	}
	tmp := make([]keyed, len(nodes))
	for i, n := range nodes {
		tmp[i] = keyed{rank: nodeTypeRank[n.Type], label: strings.ToLower(n.Label), node: n}
	}
	slices.SortFunc(tmp, func(a, b keyed) int {
		return cmp.Or(cmp.Compare(a.rank, b.rank), strings.Compare(a.label, b.label), strings.Compare(a.node.ID, b.node.ID))
	})
	out := make([]TopoNode, len(tmp))
	for i := range tmp {
		out[i] = tmp[i].node
	}
	return out
}

func sortEdges(edges []TopoEdge) []TopoEdge {
	slices.SortFunc(edges, func(a, b TopoEdge) int {
		return cmp.Or(cmp.Compare(edgeTypeRank[a.Type], edgeTypeRank[b.Type]),
			strings.Compare(a.Source, b.Source), strings.Compare(a.Target, b.Target))
	})
	return edges
}
