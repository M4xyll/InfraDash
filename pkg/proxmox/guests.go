package proxmox

import "context"

// QemuConfig returns the parsed configuration of a VM. Requires VM.Audit.
func (c *Client) QemuConfig(ctx context.Context, node string, vmid int) (*GuestConfig, error) {
	raw, err := c.guestConfig(ctx, node, GuestTypeQemu, vmid)
	if err != nil {
		return nil, err
	}
	return parseQemuConfig(raw), nil
}

// LXCConfig returns the parsed configuration of a container. Requires VM.Audit.
func (c *Client) LXCConfig(ctx context.Context, node string, vmid int) (*GuestConfig, error) {
	raw, err := c.guestConfig(ctx, node, GuestTypeLXC, vmid)
	if err != nil {
		return nil, err
	}
	return parseLXCConfig(raw), nil
}

// guestConfig fetches a config as a flat key -> string map (numbers are kept
// in their textual form so parsing is identical whatever the JSON type).
func (c *Client) guestConfig(ctx context.Context, node, guestType string, vmid int) (map[string]string, error) {
	path, err := guestPath(node, guestType, vmid, "/config")
	if err != nil {
		return nil, err
	}
	var w map[string]flexString
	if err := c.get(ctx, path, nil, &w); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(w))
	for k, v := range w {
		out[k] = string(v)
	}
	return out, nil
}

// QemuAgentInterfaces asks the QEMU guest agent for the guest's interfaces.
// It fails (HTTP 500) when the agent is not running. Requires
// VM.GuestAgent.Audit (PVE 9) or VM.Monitor (PVE 8).
func (c *Client) QemuAgentInterfaces(ctx context.Context, node string, vmid int) ([]GuestInterface, error) {
	path, err := guestPath(node, GuestTypeQemu, vmid, "/agent/network-get-interfaces")
	if err != nil {
		return nil, err
	}
	var w struct {
		Result []wireAgentInterface `json:"result"`
	}
	if err := c.get(ctx, path, nil, &w); err != nil {
		return nil, err
	}
	out := make([]GuestInterface, 0, len(w.Result))
	for _, i := range w.Result {
		out = append(out, i.toInterface())
	}
	return out, nil
}

// LXCInterfaces returns the interfaces of a running container. Requires VM.Audit.
func (c *Client) LXCInterfaces(ctx context.Context, node string, vmid int) ([]GuestInterface, error) {
	path, err := guestPath(node, GuestTypeLXC, vmid, "/interfaces")
	if err != nil {
		return nil, err
	}
	var w []wireLXCInterface
	if err := c.get(ctx, path, nil, &w); err != nil {
		return nil, err
	}
	out := make([]GuestInterface, 0, len(w))
	for _, i := range w {
		out = append(out, i.toInterface())
	}
	return out, nil
}
