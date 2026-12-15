package inventory

// buildTree assembles GET /assets/tree from the locations and a flat,
// name-ordered list of assets. Roots are assets without parent, or whose
// parent is not part of the list (defensive: rows written outside this
// module); they are grouped by location, the others listed as unassigned.
// Every location appears, even without assets, so the UI can show it.
func buildTree(locs []Location, rows []treeRow) AssetTree {
	present := make(map[string]bool, len(rows))
	for _, r := range rows {
		present[r.ID] = true
	}
	children := map[string][]treeRow{}
	var roots []treeRow
	for _, r := range rows {
		if r.ParentID != nil && present[*r.ParentID] && *r.ParentID != r.ID {
			children[*r.ParentID] = append(children[*r.ParentID], r)
			continue
		}
		roots = append(roots, r)
	}

	byLocation := map[string][]TreeNode{}
	unassigned := []TreeNode{}
	known := make(map[string]bool, len(locs))
	for _, l := range locs {
		known[l.ID] = true
	}
	for _, r := range roots {
		node := buildNode(r, children, 0)
		if r.LocationID != nil && known[*r.LocationID] {
			byLocation[*r.LocationID] = append(byLocation[*r.LocationID], node)
			continue
		}
		unassigned = append(unassigned, node)
	}

	out := AssetTree{Locations: make([]LocationTree, 0, len(locs)), Unassigned: unassigned}
	for _, l := range locs {
		nodes := byLocation[l.ID]
		if nodes == nil {
			nodes = []TreeNode{}
		}
		out.Locations = append(out.Locations, LocationTree{Location: l, Assets: nodes})
	}
	return out
}

// maxTreeDepth stops the recursion on corrupted data; real trees have three
// levels at most.
const maxTreeDepth = 16

func buildNode(r treeRow, children map[string][]treeRow, depth int) TreeNode {
	n := TreeNode{ID: r.ID, Kind: r.Kind, Subtype: r.Subtype, Name: r.Name, Status: r.Status, Children: []TreeNode{}}
	if depth >= maxTreeDepth {
		return n
	}
	for _, c := range children[r.ID] {
		n.Children = append(n.Children, buildNode(c, children, depth+1))
	}
	return n
}
