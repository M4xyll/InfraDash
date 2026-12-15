package proxmox

import (
	"context"
	"fmt"
	"net/url"
)

// Resource type filters accepted by ClusterResources.
const (
	ResourceTypeAll     = ""
	ResourceTypeVM      = "vm" // qemu and lxc guests
	ResourceTypeStorage = "storage"
	ResourceTypeNode    = "node"
)

// ClusterResources returns GET /cluster/resources, optionally filtered by type
// ("vm", "storage", "node" or "" for everything). Entries are only visible when
// the token has the matching audit privilege (VM.Audit, Datastore.Audit...).
func (c *Client) ClusterResources(ctx context.Context, typ string) ([]Resource, error) {
	var query url.Values
	switch typ {
	case ResourceTypeAll:
	case ResourceTypeVM, ResourceTypeStorage, ResourceTypeNode:
		query = url.Values{"type": {typ}}
	default:
		return nil, fmt.Errorf("%w: unsupported resource type %q", ErrInvalidArgument, typ)
	}
	var w []wireResource
	if err := c.get(ctx, "/cluster/resources", query, &w); err != nil {
		return nil, err
	}
	out := make([]Resource, 0, len(w))
	for _, r := range w {
		out = append(out, r.toResource())
	}
	return out, nil
}
