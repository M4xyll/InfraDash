package proxmox

import "context"

// Version returns the pve-manager version of the endpoint (GET /version). Any
// valid token may call it, which makes it a good connectivity/auth check.
func (c *Client) Version(ctx context.Context) (*VersionInfo, error) {
	var w wireVersion
	if err := c.get(ctx, "/version", nil, &w); err != nil {
		return nil, err
	}
	return w.toVersion(), nil
}
