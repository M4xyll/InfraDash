package seed

import (
	"reflect"
	"testing"
)

func testGraph() []LayoutNode {
	nodes := []LayoutNode{{ID: "internet", Type: "internet"}}
	for _, loc := range []string{"a", "b"} {
		lid := "location:" + loc
		nodes = append(nodes, LayoutNode{ID: lid, Type: "location", Label: loc})
		for s := range 8 {
			sid := lid + "-server:" + itoa(s)
			nodes = append(nodes, LayoutNode{ID: sid, Type: "server", Parent: lid, Label: "srv" + itoa(s)})
			for v := range 3 {
				vid := sid + "-vm:" + itoa(v)
				nodes = append(nodes, LayoutNode{ID: vid, Type: "vm", Parent: sid, Label: "vm" + itoa(v)})
				nodes = append(nodes, LayoutNode{ID: vid + "-ct", Type: "container", Parent: vid, Label: "ct"})
			}
			nodes = append(nodes, LayoutNode{ID: sid + "-pool", Type: "storage_pool", Parent: sid, Label: "local"})
		}
		nodes = append(nodes, LayoutNode{ID: lid + "-bt", Type: "backup_target", Parent: lid, Label: "pbs"})
	}
	return append(nodes, LayoutNode{ID: "server:orphan", Type: "server", Label: "orphan"})
}

func TestLayoutPlacesEveryNodeWithoutOverlap(t *testing.T) {
	nodes := testGraph()
	l := ComputeLayout(nodes)
	if len(l.Positions) != len(nodes) {
		t.Fatalf("%d positions for %d nodes", len(l.Positions), len(nodes))
	}
	type box struct{ x0, y0, x1, y1 float64 }
	boxes := map[string]box{}
	for _, n := range nodes {
		p, sz := l.Positions[n.ID], topoNodeSize[n.Type]
		boxes[n.ID] = box{p.X, p.Y, p.X + sz.W, p.Y + sz.H}
	}
	for a, ba := range boxes {
		for b, bb := range boxes {
			if a < b && ba.x0 < bb.x1 && bb.x0 < ba.x1 && ba.y0 < bb.y1 && bb.y0 < ba.y1 {
				t.Fatalf("%s and %s overlap", a, b)
			}
		}
	}
	// Lists sit under their server, indented, children below parents.
	srv, vm := l.Positions["location:a-server:0"], l.Positions["location:a-server:0-vm:0"]
	ct := l.Positions["location:a-server:0-vm:0-ct"]
	if vm.Y <= srv.Y || vm.X != srv.X+stackIndent || ct.X != vm.X+stackNestedIndent || ct.Y <= vm.Y {
		t.Fatalf("stacked list misplaced: server %v vm %v container %v", srv, vm, ct)
	}
	if l.Viewport.Zoom <= 0 || l.Viewport.Zoom > 1 {
		t.Fatalf("zoom %v", l.Viewport.Zoom)
	}
	if !reflect.DeepEqual(l, ComputeLayout(nodes)) {
		t.Fatal("layout is not deterministic")
	}
}
