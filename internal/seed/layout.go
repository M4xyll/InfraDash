package seed

import (
	"cmp"
	"math"
	"slices"
)

// The topology layout mirrors the web canvas geometry
// (web/src/features/topology/lib/constants.ts): a top-down tree internet →
// locations → servers, each server followed by the indented list of its
// VMs, containers and pools. Saved positions always win in the UI, so the
// seeded layout must look like one an operator arranged.

type nodeSize struct{ W, H float64 }

var topoNodeSize = map[string]nodeSize{
	"internet": {160, 112}, "location": {272, 56}, "server": {256, 124}, "vm": {212, 40},
	"container": {176, 30}, "backup_target": {216, 60}, "storage_pool": {216, 60},
}

const (
	stackIndent       = 32
	stackNestedIndent = 24
	stackGap          = 8
	stackTop          = 40 // server bottom → first list item
	layerGap          = 76
	columnGap         = 56
	laneGap           = 64
	bandGap           = 120 // between two locations
	maxColumns        = 6   // per row of a location
	viewportWidth     = 1600.0
)

// LayoutNode is the part of a topology node the layout needs.
type LayoutNode struct {
	ID, Type, Parent, Label string
}

// XY is a canvas position (top-left corner of the node).
type XY struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Viewport is the saved camera of a layout.
type Viewport struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Zoom float64 `json:"zoom"`
}

// Layout is the body of a saved topology layout.
type Layout struct {
	Positions map[string]XY
	Viewport  Viewport
}

// stackable node types are listed under their server.
func stackable(t string) bool { return t == "vm" || t == "container" || t == "storage_pool" }

type layoutTree struct {
	byID     map[string]LayoutNode
	children map[string][]string
}

func newLayoutTree(nodes []LayoutNode) layoutTree {
	t := layoutTree{byID: map[string]LayoutNode{}, children: map[string][]string{}}
	for _, n := range nodes {
		t.byID[n.ID] = n
	}
	for _, n := range nodes {
		if _, ok := t.byID[n.Parent]; ok {
			t.children[n.Parent] = append(t.children[n.Parent], n.ID)
		} else {
			t.children[""] = append(t.children[""], n.ID)
		}
	}
	for k := range t.children {
		slices.SortFunc(t.children[k], t.order)
	}
	return t
}

// typeRank orders a list: VMs (with their containers), containers, pools.
var typeRank = map[string]int{"server": 0, "vm": 1, "container": 2, "backup_target": 3, "storage_pool": 4}

func (t layoutTree) order(a, b string) int {
	na, nb := t.byID[a], t.byID[b]
	return cmp.Or(cmp.Compare(typeRank[na.Type], typeRank[nb.Type]), cmp.Compare(na.Label, nb.Label), cmp.Compare(a, b))
}

// ComputeLayout places every node. Pure and deterministic.
func ComputeLayout(nodes []LayoutNode) Layout {
	t := newLayoutTree(nodes)
	pos := map[string]XY{}
	internetH := topoNodeSize["internet"].H
	locY := internetH + layerGap
	colY := locY + topoNodeSize["location"].H + layerGap

	var bands [][]string // per location: its columns; last band = unassigned roots
	var locations, loose []string
	for _, id := range t.children[""] {
		switch t.byID[id].Type {
		case "internet":
		case "location":
			locations = append(locations, id)
		default:
			loose = append(loose, id)
		}
	}
	for _, l := range locations {
		bands = append(bands, t.children[l])
	}
	if len(loose) > 0 {
		bands = append(bands, loose)
	}

	x, maxY := 0.0, colY
	for i, cols := range bands {
		width, bottom := t.placeBand(cols, x, colY, pos)
		if i < len(locations) {
			lw := topoNodeSize["location"].W
			width = math.Max(width, lw)
			pos[locations[i]] = XY{X: x + (width-lw)/2, Y: locY}
		}
		maxY = math.Max(maxY, bottom)
		x += width + bandGap
	}
	total := math.Max(x-bandGap, topoNodeSize["internet"].W)
	for _, id := range t.children[""] {
		if t.byID[id].Type == "internet" {
			pos[id] = XY{X: (total - topoNodeSize["internet"].W) / 2, Y: 0}
		}
	}
	zoom := math.Min(1, math.Max(0.1, viewportWidth/(total+96)))
	return Layout{Positions: pos, Viewport: Viewport{
		X: math.Round((viewportWidth - total*zoom) / 2), Y: 24, Zoom: math.Round(zoom*1000) / 1000}}
}

// placeBand lays out the columns of a location in rows of maxColumns and
// returns the band width and bottom.
func (t layoutTree) placeBand(cols []string, x0, y0 float64, pos map[string]XY) (float64, float64) {
	width, y := 0.0, y0
	for start := 0; start < len(cols); start += maxColumns {
		row := cols[start:min(start+maxColumns, len(cols))]
		x, rowBottom := x0, y
		for _, id := range row {
			w, bottom := t.placeColumn(id, x, y, pos)
			x += w + columnGap
			rowBottom = math.Max(rowBottom, bottom)
		}
		width = math.Max(width, x-columnGap-x0)
		y = rowBottom + laneGap
	}
	return width, y - laneGap
}

// placeColumn places a node and, for a server, its stacked list.
func (t layoutTree) placeColumn(id string, x, y float64, pos map[string]XY) (float64, float64) {
	size := topoNodeSize[t.byID[id].Type]
	pos[id] = XY{X: x, Y: y}
	width, bottom := size.W, y+size.H
	if t.byID[id].Type != "server" {
		return width, bottom
	}
	itemY := bottom + stackTop
	var walk func(parent string, depth int)
	walk = func(parent string, depth int) {
		for _, c := range t.children[parent] {
			n := t.byID[c]
			if !stackable(n.Type) {
				continue
			}
			dx := float64(stackIndent + (depth-1)*stackNestedIndent)
			s := topoNodeSize[n.Type]
			pos[c] = XY{X: x + dx, Y: itemY}
			width = math.Max(width, dx+s.W)
			bottom = itemY + s.H
			itemY += s.H + stackGap
			walk(c, depth+1)
		}
	}
	walk(id, 1)
	return width, bottom
}
