package seed

import (
	"errors"
	"fmt"
	"net/netip"
)

// Validate checks the coherence of a plan: unique identities, references
// that resolve, addresses inside their subnets, pools not over-filled. The
// builder runs it, so a catalog mistake fails before anything is sent.
func Validate(p *Plan) error {
	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	assets := map[string]bool{}
	names := map[string]bool{}
	docker := map[string]bool{}
	for _, s := range p.Servers {
		if assets[s.Key] || names[s.Name] {
			fail("duplicate server %s", s.Name)
		}
		assets[s.Key], names[s.Name], docker[s.Key] = true, true, s.Agent.Docker
	}
	refs := map[string]bool{}
	for _, v := range p.VMs {
		if assets[v.Key] || names[v.Name] {
			fail("duplicate vm %s", v.Name)
		}
		assets[v.Key], names[v.Name], docker[v.Key] = true, true, v.Agent.Docker
		if !assets[v.Parent] || v.Parent[:4] != "srv:" {
			fail("vm %s: unknown parent %s", v.Name, v.Parent)
		}
		if v.Agent.Enabled && len(v.MACs) == 0 {
			fail("vm %s: agent without MAC", v.Name)
		}
		for _, r := range append([]string{v.Ref}, diskRefs(v)...) {
			if r != "" && refs[r] {
				fail("duplicate external reference %s", r)
			}
			refs[r] = true
		}
	}
	cts := map[string]bool{}
	for _, c := range p.Containers {
		if cts[c.Key] || refs["docker:"+c.ID] {
			fail("duplicate container %s", c.Key)
		}
		cts[c.Key], refs["docker:"+c.ID] = true, true
		if !docker[c.Host] {
			fail("container %s: host %s does not run Docker", c.Key, c.Host)
		}
	}
	validateAddresses(p, assets, fail)
	pools := validatePools(p, assets, fail)
	for _, v := range p.VMs {
		for _, d := range v.Disks {
			if !pools[d.Pool] {
				fail("vm %s: disk on unknown pool %s", v.Name, d.Pool)
			}
		}
	}
	for _, a := range p.Allocs {
		if !pools[a.Pool] || !assets[a.Asset] || a.Size <= 0 {
			fail("allocation %s: bad pool, asset or size", a.Name)
		}
	}
	targets := map[string]bool{}
	for _, t := range p.Targets {
		targets[t.Key] = true
		if t.Asset != "" && !assets[t.Asset] {
			fail("backup target %s: unknown asset", t.Name)
		}
	}
	for _, j := range p.Jobs {
		if !targets[j.Target] || !assets[j.Asset] {
			fail("backup job %s: unknown target or asset", j.Name)
		}
	}
	monitors := map[string]bool{}
	for _, m := range p.Monitors {
		if monitors[m.Name] || !assets[m.Asset] || m.Target == "" || m.Interval < 10 {
			fail("monitor %s: duplicate, unknown asset or bad target", m.Name)
		}
		monitors[m.Name] = true
	}
	for _, a := range p.Attacks {
		if _, err := netip.ParseAddr(a.IP); err != nil || a.PeakBps <= 0 {
			fail("attack %s: bad address or peak", a.ID)
		}
	}
	return errors.Join(errs...)
}

func diskRefs(v VM) []string {
	out := make([]string, 0, len(v.Disks))
	for _, d := range v.Disks {
		out = append(out, d.Ref)
	}
	return out
}

func validateAddresses(p *Plan, assets map[string]bool, fail func(string, ...any)) {
	subnets := map[string]netip.Prefix{}
	gateways := map[string]string{}
	for _, s := range p.Subnets {
		pr, err := netip.ParsePrefix(s.CIDR)
		if err != nil || pr.Masked() != pr {
			fail("subnet %s: bad cidr", s.CIDR)
			continue
		}
		subnets[s.Key], gateways[s.Key] = pr, s.Gateway
		if s.RoutedTo != "" && !assets[s.RoutedTo] {
			fail("subnet %s: routed to unknown asset", s.CIDR)
		}
	}
	seen := map[string]bool{}
	for _, a := range p.Addresses {
		ip, err := netip.ParseAddr(a.IP)
		switch {
		case err != nil:
			fail("address %q: invalid", a.IP)
			continue
		case seen[a.IP]:
			fail("address %s: duplicate", a.IP)
		case a.Asset != "" && !assets[a.Asset]:
			fail("address %s: unknown asset %s", a.IP, a.Asset)
		case a.Status == "assigned" && a.Asset == "":
			fail("address %s: assigned without asset (the API requires one)", a.IP)
		case a.Primary && a.Asset == "":
			fail("address %s: primary without asset", a.IP)
		case a.ReservedUntil > 0 && a.Status != "reserved":
			fail("address %s: reserved_until on a %s address", a.IP, a.Status)
		}
		seen[a.IP] = true
		pr, ok := subnets[a.Subnet]
		if !ok || !pr.Contains(ip) {
			fail("address %s: not inside subnet %q", a.IP, a.Subnet)
			continue
		}
		if a.IP == gateways[a.Subnet] {
			fail("address %s: is the gateway of its subnet", a.IP)
		}
		if ip.Is4() && pr.Bits() < 31 && (ip == pr.Addr() || ip == lastAddr(pr)) {
			fail("address %s: network or broadcast address", a.IP)
		}
	}
}

func validatePools(p *Plan, assets map[string]bool, fail func(string, ...any)) map[string]bool {
	pools := map[string]bool{}
	for _, pl := range p.Pools {
		if pools[pl.Key] {
			fail("duplicate pool %s", pl.Key)
		}
		pools[pl.Key] = true
		if pl.Used < 0 || pl.Used > pl.Total || pl.Total <= 0 {
			fail("pool %s: used %d of %d", pl.Key, pl.Used, pl.Total)
		}
		if pl.Host != "" && !assets[pl.Host] {
			fail("pool %s: unknown host", pl.Key)
		}
		if pl.Source != SourceManual && len(pl.Reporters) == 0 {
			fail("pool %s: discovered pool without reporter", pl.Key)
		}
	}
	return pools
}
