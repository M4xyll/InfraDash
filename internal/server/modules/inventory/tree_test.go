package inventory

import (
	"encoding/json"
	"testing"
)

func TestBuildTree(t *testing.T) {
	locA, locB := "loc-a", "loc-b"
	srv1, srv2, vm1 := "srv1", "srv2", "vm1"
	missing := "gone"
	locs := []Location{{ID: locA, Name: "A"}, {ID: locB, Name: "B"}}
	rows := []treeRow{
		{ID: "ct1", Kind: kindContainer, Name: "ct1", ParentID: &vm1, LocationID: &locA},
		{ID: srv1, Kind: kindServer, Name: "srv1", LocationID: &locA},
		{ID: srv2, Kind: kindServer, Name: "srv2"},
		{ID: vm1, Kind: kindVM, Name: "vm1", ParentID: &srv1, LocationID: &locA},
		{ID: "vm2", Kind: kindVM, Name: "vm2", ParentID: &srv2},
		{ID: "orphan", Kind: kindVM, Name: "orphan", ParentID: &missing, LocationID: &locA},
	}
	tree := buildTree(locs, rows)

	if len(tree.Locations) != 2 || tree.Locations[0].Location.ID != locA || tree.Locations[1].Location.ID != locB {
		t.Fatalf("locations = %+v", tree.Locations)
	}
	a := tree.Locations[0].Assets
	if len(a) != 2 || a[0].ID != srv1 || a[1].ID != "orphan" {
		t.Fatalf("location A roots = %+v", a)
	}
	if len(a[0].Children) != 1 || a[0].Children[0].ID != vm1 || len(a[0].Children[0].Children) != 1 ||
		a[0].Children[0].Children[0].ID != "ct1" {
		t.Fatalf("srv1 subtree = %+v", a[0])
	}
	if b := tree.Locations[1].Assets; b == nil || len(b) != 0 {
		t.Fatalf("empty location must have [] assets, got %#v", b)
	}
	if len(tree.Unassigned) != 1 || tree.Unassigned[0].ID != srv2 || tree.Unassigned[0].Children[0].ID != "vm2" {
		t.Fatalf("unassigned = %+v", tree.Unassigned)
	}

	// Lists are never null in JSON.
	raw, err := json.Marshal(buildTree(nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"locations":[],"unassigned":[]}` {
		t.Fatalf("empty tree JSON = %s", raw)
	}
	leaf, _ := json.Marshal(tree.Locations[0].Assets[0].Children[0].Children[0])
	if string(leaf) != `{"id":"ct1","kind":"container","subtype":"","name":"ct1","status":"","children":[]}` {
		t.Fatalf("leaf JSON = %s", leaf)
	}
}

func TestBuildTreeSelfParent(t *testing.T) {
	self := "x"
	tree := buildTree(nil, []treeRow{{ID: self, Kind: kindVM, Name: "x", ParentID: &self}})
	if len(tree.Unassigned) != 1 {
		t.Fatalf("self-parented row lost: %+v", tree)
	}
}
