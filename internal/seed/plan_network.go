package seed

import (
	"net/netip"
	"strings"
	"time"
)

func (b *builder) addSubnets() {
	for i := range subnetCatalog {
		s := &subnetCatalog[i]
		if !b.p.Size.includes(s.min) {
			continue
		}
		b.subnets[s.key] = s
		b.p.Subnets = append(b.p.Subnets, Subnet{
			Key: s.key, CIDR: s.cidr, Name: s.name, Description: s.desc, Location: s.site,
			RoutedTo: routedKey(s.routedTo), VLAN: s.vlan, Gateway: s.gateway, DNS: s.dns,
			Public: s.public, Tags: s.tags,
		})
	}
}

func routedKey(server string) string {
	if server == "" {
		return ""
	}
	return serverKey(server)
}

// subnetOf returns the most specific plan subnet containing addr.
func (b *builder) subnetOf(addr string) *subnetSpec {
	ip, err := netip.ParseAddr(addr)
	if err != nil {
		return nil
	}
	var best *subnetSpec
	for _, s := range b.subnets {
		p := netip.MustParsePrefix(s.cidr)
		if p.Contains(ip) && (best == nil || p.Bits() > prefixBits(best.cidr)) {
			best = s
		}
	}
	return best
}

func prefixBits(cidr string) int { return netip.MustParsePrefix(cidr).Bits() }

// addAddresses lists every IPAM row the dataset ends up with: manual rows of
// servers, reservations, VIPs and DHCP leases (API), addresses reported by
// agents for Proxmox guests, and customer addresses taken with the allocate
// endpoint (simulated here in the order the applier allocates them).
func (b *builder) addAddresses(guests []guestSpec) {
	for i := range b.p.Servers {
		s := &b.p.Servers[i]
		spec := b.servers[s.Name]
		for _, n := range s.NICs {
			for j, cidr := range n.Addresses {
				ip := strings.SplitN(cidr, "/", 2)[0]
				if b.subnetOf(ip) == nil {
					continue // docker bridges and other private noise
				}
				primary := (ip == spec.pub4 || (spec.pub4 == "" && ip == spec.priv4) || ip == spec.pub6)
				b.addAddress(Address{IP: ip, Status: "assigned", Asset: s.Key, Iface: n.Name, MAC: n.MAC,
					DNSName: dnsIf(j == 0 && primary, s.Name, spec.site), Primary: primary, Source: SourceManual,
					Description: nicRole(n.Name, ip)})
			}
		}
	}
	for _, e := range extraAddressCatalog {
		if !b.p.Size.includes(e.min) || b.subnetOf(e.ip) == nil {
			continue
		}
		a := Address{IP: e.ip, Status: e.status, DNSName: e.dns, Description: e.desc, Source: SourceManual,
			ReservedUntil: e.reservedUntil}
		if e.asset != "" {
			if _, ok := b.srvIndex[e.asset]; !ok {
				continue
			}
			a.Asset = serverKey(e.asset)
		}
		b.addAddress(a)
	}
	for _, rg := range rangeCatalog {
		if !b.p.Size.includes(rg.min) {
			continue
		}
		ip := netip.MustParseAddr(rg.from)
		for i := 0; i < rg.count; i++ {
			if b.subnetOf(ip.String()) != nil && !b.used[ip.String()] {
				b.addAddress(Address{IP: ip.String(), Status: rg.status, Description: rg.desc, Source: SourceManual})
			}
			ip = ip.Next()
		}
	}
	b.addDHCP()
	for i := range b.p.VMs {
		v := &b.p.VMs[i]
		if v.Discovered && v.Running() {
			for _, ip := range v.IPs {
				b.addAddress(Address{IP: ip, Status: "assigned", Asset: v.Key, MAC: firstOr(v.MACs), Source: SourceAgent})
			}
		}
	}
	for i := range guests {
		if guests[i].allocFrom != "" {
			b.allocate(&guests[i])
		}
	}
}

func (b *builder) addAddress(a Address) {
	if sn := b.subnetOf(a.IP); sn != nil {
		a.Subnet = sn.key
	}
	b.used[a.IP] = true
	b.p.Addresses = append(b.p.Addresses, a)
}

func dnsIf(ok bool, name, site string) string {
	if ok {
		return dnsName(name, site)
	}
	return ""
}

func nicRole(iface, ip string) string {
	switch {
	case strings.Contains(ip, ":"):
		return "IPv6 (" + iface + ")"
	case strings.HasPrefix(ip, "10."):
		return "Private (" + iface + ")"
	default:
		return "Public (" + iface + ")"
	}
}

func firstOr(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[0]
}

// addDHCP adds the home LAN leases (.100 upwards).
func (b *builder) addDHCP() {
	if b.subnets["home-lan"] == nil {
		return
	}
	r := newRNG(b.seed, "dhcp")
	base := netip.MustParseAddr("10.30.0.100")
	for i := 0; i < dhcpLeases(b.p.Size); i++ {
		client := dhcpClients[i%len(dhcpClients)]
		if i >= len(dhcpClients) {
			client += "-" + itoa(i/len(dhcpClients)+1)
		}
		b.addAddress(Address{IP: base.String(), Status: "dhcp", DNSName: client + ".home.arpa",
			MAC:         r.mac(pick(r, []string{"f0:18:98", "a4:83:e7", "3c:22:fb", "b8:27:eb", "dc:a6:32"})),
			Description: "DHCP lease", Source: SourceManual})
		base = base.Next()
	}
}

// allocate simulates POST /ipam/subnets/{id}/allocate for a customer VM:
// the first host address of the subnet that is neither the gateway nor
// already recorded.
func (b *builder) allocate(g *guestSpec) {
	sn := b.subnets[g.allocFrom]
	idx, ok := b.vmIndex[g.name]
	if sn == nil || !ok {
		return
	}
	ip, ok := firstFree(sn, b.used)
	if !ok {
		return
	}
	v := &b.p.VMs[idx]
	v.IPs = append(v.IPs, ip)
	for i := range v.NICs {
		if v.NICs[i].Uplink {
			v.NICs[i].Addresses = append(v.NICs[i].Addresses, ip+"/"+itoa(prefixBits(sn.cidr)))
		}
	}
	b.addAddress(Address{IP: ip, Status: "assigned", Asset: v.Key, Primary: true, Allocate: true,
		DNSName: v.Name + ".vps." + demoDomain, Description: "Customer: " + g.customer, Source: SourceManual})
}

// firstFree returns the first usable IPv4 host address of sn not in used.
func firstFree(sn *subnetSpec, used map[string]bool) (string, bool) {
	p := netip.MustParsePrefix(sn.cidr)
	if !p.Addr().Is4() {
		return "", false
	}
	last := lastAddr(p)
	for a := p.Addr().Next(); a.IsValid() && a.Less(last); a = a.Next() {
		if s := a.String(); !used[s] && s != sn.gateway {
			return s, true
		}
	}
	return "", false
}

// lastAddr is the broadcast address of an IPv4 prefix.
func lastAddr(p netip.Prefix) netip.Addr {
	b := p.Masked().Addr().As4()
	host := uint32(1)<<(32-p.Bits()) - 1
	v := uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
	v |= host
	return netip.AddrFrom4([4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)})
}

// reservedUntil converts a relative reservation to a timestamp.
func reservedUntil(a Address, now time.Time) *time.Time {
	if a.ReservedUntil <= 0 {
		return nil
	}
	t := now.Add(a.ReservedUntil).UTC().Truncate(time.Hour)
	return &t
}
