package collector

import "strings"

// guestPortPrefixes name the bridge ports created for guests and firewall
// plumbing; they never lead to the outside world.
var guestPortPrefixes = []string{"tap", "veth", "vnet", "fwpr", "fwln", "fwbr", "docker"}

// ResolveUplinks maps the interfaces carrying a default route to the
// interfaces whose counters measure the host's external traffic.
//
// When the default route sits on a bridge (Proxmox vmbr0, br0…), the bridge's
// own counters only see traffic addressed to the host itself: bridged VM
// traffic bypasses them. The bridge is therefore replaced by its outward
// member ports (physical NICs, bonds, VLAN interfaces), which carry host and
// guest traffic alike; this is what the dashboard's per-server bandwidth
// expects (agent-protocol.md §4). A bridge without such a port is kept.
// ports returns the member ports of a bridge (nil when not a bridge).
func ResolveUplinks(routeIfaces []string, ports func(string) []string) []string {
	var out []string
	for _, name := range routeIfaces {
		members := ports(name)
		var outward []string
		for _, m := range members {
			if !isGuestPort(m) {
				outward = append(outward, m)
			}
		}
		if len(outward) == 0 {
			out = appendUniqueString(out, name)
			continue
		}
		for _, m := range outward {
			out = appendUniqueString(out, m)
		}
	}
	return out
}

func isGuestPort(name string) bool {
	lower := strings.ToLower(name)
	for _, p := range guestPortPrefixes {
		if strings.HasPrefix(lower, p) {
			return true
		}
	}
	return false
}
