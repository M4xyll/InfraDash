package seed

import (
	"context"
	"net/http"
)

// layoutName names the seeded default topology layout.
const layoutName = "Demo overview"

// seedLayout saves a hand-arranged-looking default layout of the graph as
// the server returns it (node ids are "<type>:<uuid>").
func (s *Seeder) seedLayout(ctx context.Context) error {
	var g apiGraph
	if err := s.C.Do(ctx, http.MethodGet, "/topology/graph?include=containers,backups,storage", nil, &g); err != nil {
		return err
	}
	nodes := make([]LayoutNode, 0, len(g.Nodes))
	for _, n := range g.Nodes {
		ln := LayoutNode{ID: n.ID, Type: n.Type, Label: n.Label}
		if n.Parent != nil {
			ln.Parent = *n.Parent
		}
		nodes = append(nodes, ln)
	}
	l := ComputeLayout(nodes)
	if err := s.post(ctx, "/topology/layouts", map[string]any{
		"name": layoutName, "is_default": true, "positions": l.Positions, "viewport": l.Viewport,
		"options": map[string]any{"direction": "DOWN", "collapsed": []string{}},
	}, nil); err != nil {
		return err
	}
	s.Log("  %d node positions saved", len(l.Positions))
	return nil
}
