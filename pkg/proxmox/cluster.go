package proxmox

import (
	"context"
	"sort"
)

// ClusterStatus returns GET /cluster/status: one "cluster" entry when the node
// is clustered, plus one entry per node. Requires Sys.Audit.
func (c *Client) ClusterStatus(ctx context.Context) ([]ClusterStatusEntry, error) {
	var w []wireClusterStatus
	if err := c.get(ctx, "/cluster/status", nil, &w); err != nil {
		return nil, err
	}
	out := make([]ClusterStatusEntry, 0, len(w))
	for _, e := range w {
		out = append(out, e.toEntry())
	}
	return out, nil
}

// ClusterName returns the cluster name, or "" when the node is standalone.
func (c *Client) ClusterName(ctx context.Context) (string, error) {
	st, err := c.ClusterStatus(ctx)
	if err != nil {
		return "", err
	}
	name, _ := summarizeClusterStatus(st)
	return name, nil
}

// LocalNode returns the name of the node serving the API (the "local" entry of
// /cluster/status). It is "" only if the API does not flag any node as local.
func (c *Client) LocalNode(ctx context.Context) (string, error) {
	st, err := c.ClusterStatus(ctx)
	if err != nil {
		return "", err
	}
	_, local := summarizeClusterStatus(st)
	return local, nil
}

// summarizeClusterStatus extracts the cluster name ("" when standalone) and the
// local node name. A standalone status with a single node is treated as local
// even if the flag is missing.
func summarizeClusterStatus(st []ClusterStatusEntry) (clusterName, localNode string) {
	var nodes []string
	for _, e := range st {
		switch e.Type {
		case "cluster":
			clusterName = e.Name
		case "node":
			nodes = append(nodes, e.Name)
			if e.Local && localNode == "" {
				localNode = e.Name
			}
		}
	}
	if localNode == "" && clusterName == "" && len(nodes) == 1 {
		localNode = nodes[0]
	}
	return clusterName, localNode
}

// Nodes returns GET /nodes sorted by name.
func (c *Client) Nodes(ctx context.Context) ([]Node, error) {
	var w []wireNode
	if err := c.get(ctx, "/nodes", nil, &w); err != nil {
		return nil, err
	}
	out := make([]Node, 0, len(w))
	for _, n := range w {
		if n.Node == "" {
			continue
		}
		out = append(out, n.toNode())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// NodeStatus returns GET /nodes/{node}/status. Requires Sys.Audit.
func (c *Client) NodeStatus(ctx context.Context, node string) (*NodeStatus, error) {
	path, err := nodePath(node, "/status")
	if err != nil {
		return nil, err
	}
	var w wireNodeStatus
	if err := c.get(ctx, path, nil, &w); err != nil {
		return nil, err
	}
	return w.toNodeStatus(), nil
}
