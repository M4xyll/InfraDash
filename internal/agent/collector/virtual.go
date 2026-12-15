package collector

import (
	"os"
	"path/filepath"
	"strings"
)

// virtualPrefixes are interface name patterns of software interfaces
// (agent-protocol.md §7 plus the usual container/VPN/overlay drivers).
var virtualPrefixes = []string{
	"veth", "docker", "br-", "virbr", "tap", "fwbr", "fwpr", "fwln", "vmbr", "bond",
	"vnet", "tun", "wg", "tailscale", "zt", "cni", "flannel", "cali", "cilium", "kube-",
	"vxlan", "geneve", "dummy", "ifb", "gre", "gretap", "erspan", "ip6tnl", "ip6gre", "sit", "ipip",
	"lxcbr", "lxdbr", "podman", "macvtap", "nlmon", "ovs-", "weave", "vlan",
}

// IsVirtualInterface reports whether an interface is virtual: it has no
// backing device (/sys/class/net/<name>/device absent: bridges, bonds, VLANs,
// veth, tunnels…) or its name matches a well-known software pattern.
// hasDevice is the result of the sysfs check.
func IsVirtualInterface(name string, hasDevice bool) bool {
	if name == "lo" || !hasDevice {
		return true
	}
	lower := strings.ToLower(name)
	for _, p := range virtualPrefixes {
		if strings.HasPrefix(lower, p) {
			return true
		}
	}
	return false
}

// sysfs reads interface attributes below a /sys root (tests use a fixture tree).
type sysfs struct {
	root string // "/sys" in production
}

// hasDevice reports whether /sys/class/net/<name>/device exists, i.e. the
// interface is backed by a (physical or paravirtual) device.
func (s sysfs) hasDevice(name string) bool {
	if !validIfaceName(name) {
		return false
	}
	_, err := os.Stat(filepath.Join(s.root, "class/net", name, "device"))
	return err == nil
}

// bridgePorts returns the member interfaces of a bridge (empty when name is
// not a bridge).
func (s sysfs) bridgePorts(name string) []string {
	if !validIfaceName(name) {
		return nil
	}
	entries, err := os.ReadDir(filepath.Join(s.root, "class/net", name, "brif"))
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if validIfaceName(e.Name()) {
			out = append(out, e.Name())
		}
	}
	return out
}

// speedMbps returns the negotiated link speed, 0 when unknown (virtual
// interfaces, link down, or the "-1"/huge values some drivers report).
func (s sysfs) speedMbps(name string) int {
	if !validIfaceName(name) {
		return 0
	}
	data, err := os.ReadFile(filepath.Join(s.root, "class/net", name, "speed"))
	if err != nil {
		return 0
	}
	v := strings.TrimSpace(string(data))
	n := 0
	for i := 0; i < len(v); i++ {
		if v[i] < '0' || v[i] > '9' || n > 10_000_000 {
			return 0
		}
		n = n*10 + int(v[i]-'0')
	}
	return n
}

// validIfaceName rejects names that could escape the sysfs directory.
func validIfaceName(name string) bool {
	return name != "" && len(name) <= 64 && name != "." && name != ".." && !strings.ContainsAny(name, "/\x00")
}
