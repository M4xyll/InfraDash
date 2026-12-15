package proxmox

import (
	"net/netip"
	"strings"
)

// wireIPAddress is an address in the QEMU guest agent / LXC "ip-addresses" lists.
type wireIPAddress struct {
	Address flexString `json:"ip-address"`
	Type    flexString `json:"ip-address-type"`
	Prefix  flexInt    `json:"prefix"`
}

// wireAgentInterface is an item of the guest agent "network-get-interfaces" result.
type wireAgentInterface struct {
	Name            flexString      `json:"name"`
	HardwareAddress flexString      `json:"hardware-address"`
	IPAddresses     []wireIPAddress `json:"ip-addresses"`
}

// wireLXCInterface is an item of GET /nodes/{node}/lxc/{vmid}/interfaces. Older
// releases only send hwaddr/inet/inet6; newer ones add the agent-like fields.
type wireLXCInterface struct {
	Name            flexString      `json:"name"`
	HWAddr          flexString      `json:"hwaddr"`
	HardwareAddress flexString      `json:"hardware-address"`
	Inet            flexString      `json:"inet"`
	Inet6           flexString      `json:"inet6"`
	IPAddresses     []wireIPAddress `json:"ip-addresses"`
}

func (w wireAgentInterface) toInterface() GuestInterface {
	gi := GuestInterface{Name: string(w.Name), MAC: normalizeMAC(string(w.HardwareAddress))}
	for _, a := range w.IPAddresses {
		gi.Addresses = appendPrefix(gi.Addresses, addressPrefix(a))
	}
	return gi
}

func (w wireLXCInterface) toInterface() GuestInterface {
	mac := normalizeMAC(string(w.HardwareAddress))
	if mac == "" {
		mac = normalizeMAC(string(w.HWAddr))
	}
	gi := GuestInterface{Name: string(w.Name), MAC: mac}
	for _, a := range w.IPAddresses {
		gi.Addresses = appendPrefix(gi.Addresses, addressPrefix(a))
	}
	// Deprecated single-string fields, possibly listing several CIDRs.
	for _, field := range []flexString{w.Inet, w.Inet6} {
		for _, cidr := range strings.FieldsFunc(string(field), func(r rune) bool { return r == ' ' || r == ',' || r == ';' }) {
			gi.Addresses = appendPrefix(gi.Addresses, parseCIDROrAddr(cidr))
		}
	}
	return gi
}

// addressPrefix converts an "ip-addresses" entry; invalid entries yield the
// zero Prefix (dropped by appendPrefix).
func addressPrefix(a wireIPAddress) netip.Prefix {
	addr, err := netip.ParseAddr(strings.TrimSpace(string(a.Address)))
	if err != nil {
		return netip.Prefix{}
	}
	addr = addr.WithZone("").Unmap()
	bits := int(a.Prefix)
	if bits < 0 || bits > addr.BitLen() {
		bits = addr.BitLen()
	}
	return netip.PrefixFrom(addr, bits)
}

// parseCIDROrAddr parses "10.0.0.5/24" or a bare address (full-length prefix).
func parseCIDROrAddr(s string) netip.Prefix {
	s = strings.TrimSpace(s)
	if p, err := netip.ParsePrefix(s); err == nil {
		return netip.PrefixFrom(p.Addr().Unmap(), p.Bits())
	}
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Prefix{}
	}
	addr = addr.WithZone("").Unmap()
	return netip.PrefixFrom(addr, addr.BitLen())
}

// appendPrefix appends p when valid and not already present (same address).
func appendPrefix(list []netip.Prefix, p netip.Prefix) []netip.Prefix {
	if !p.IsValid() {
		return list
	}
	for _, existing := range list {
		if existing.Addr() == p.Addr() {
			return list
		}
	}
	return append(list, p)
}

// IsUsableGuestIP reports whether an address is worth reporting for a guest:
// loopback, link-local, multicast and unspecified addresses are excluded.
func IsUsableGuestIP(a netip.Addr) bool {
	return a.IsValid() && !a.IsLoopback() && !a.IsLinkLocalUnicast() && !a.IsLinkLocalMulticast() &&
		!a.IsInterfaceLocalMulticast() && !a.IsMulticast() && !a.IsUnspecified()
}

// GuestIPAddresses flattens interfaces into the deduplicated list of usable
// addresses (no mask), in interface order. The result is never nil.
func GuestIPAddresses(ifaces []GuestInterface) []string {
	out := []string{}
	for _, iface := range ifaces {
		for _, p := range iface.Addresses {
			if IsUsableGuestIP(p.Addr()) {
				out = appendUnique(out, p.Addr().String())
			}
		}
	}
	return out
}
