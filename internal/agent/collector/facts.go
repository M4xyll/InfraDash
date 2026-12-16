package collector

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"

	"github.com/M4xyll/InfraDash/pkg/protocol"
)

// EnrollFacts is what the agent tells the server when enrolling: enough to
// name the asset and to auto-link an in-guest agent with a VM discovered
// through Proxmox (MAC addresses first, then hostname).
type EnrollFacts struct {
	Host         protocol.HostInfo
	MACAddresses []string
	IPAddresses  []string
	Capabilities []string
}

// EnrollFacts collects host facts, MAC and IP addresses and the capabilities
// usable with the current configuration. Partial facts are returned with an
// error describing what failed.
func (c *Collector) EnrollFacts(ctx context.Context) (EnrollFacts, error) {
	out := EnrollFacts{MACAddresses: []string{}, IPAddresses: []string{}, Capabilities: []string{}}
	var errs []error
	host, err := c.host.info(ctx)
	out.Host = host
	if err != nil {
		errs = append(errs, err)
	}
	ifaces, err := c.net.interfaces(ctx)
	if err != nil {
		errs = append(errs, err)
	}
	out.MACAddresses, out.IPAddresses = AddressFacts(ifaces)

	if c.docker != nil && c.docker.available() {
		out.Capabilities = append(out.Capabilities, protocol.CapDocker)
	}
	if c.proxmox != nil {
		out.Capabilities = append(out.Capabilities, protocol.CapProxmox)
	}
	if c.pbsDetected {
		out.Capabilities = append(out.Capabilities, protocol.CapPBS)
	}
	if c.smart != nil {
		out.Capabilities = append(out.Capabilities, protocol.CapSmart)
	}
	if c.zfs != nil {
		out.Capabilities = append(out.Capabilities, protocol.CapZFS)
	}
	return out, errors.Join(errs...)
}

// AddressFacts returns the MACs of non-virtual and uplink interfaces (the
// NICs a hypervisor knows the machine by) and every usable IP address
// without mask (loopback, link-local, multicast and unspecified excluded),
// both sorted and de-duplicated.
func AddressFacts(ifaces []protocol.NetInterface) (macs, ips []string) {
	macs, ips = []string{}, []string{}
	for _, it := range ifaces {
		if it.MAC != "" && (!it.IsVirtual || it.IsUplink) {
			macs = appendUniqueString(macs, it.MAC)
		}
		for _, a := range it.Addresses {
			p, err := netip.ParsePrefix(a)
			if err != nil {
				addr, err2 := netip.ParseAddr(strings.TrimSpace(a))
				if err2 != nil {
					continue
				}
				p = netip.PrefixFrom(addr, addr.BitLen())
			}
			ip := p.Addr().Unmap().WithZone("")
			if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsMulticast() || ip.IsUnspecified() {
				continue
			}
			ips = appendUniqueString(ips, ip.String())
		}
	}
	slices.Sort(macs)
	slices.Sort(ips)
	return macs, ips
}
