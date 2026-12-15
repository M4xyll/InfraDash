package seed

import (
	"fmt"
	"strconv"
	"time"
)

// demoDomain is the DNS zone of the fictional organisation (RFC 2606).
const demoDomain = "acme.example"

// builder accumulates a plan and the indexes needed while building it.
type builder struct {
	p        *Plan
	seed     uint64
	servers  map[string]*serverSpec // by name (catalog + generated)
	subnets  map[string]*subnetSpec // by key
	vmIndex  map[string]int         // VM name → index in p.VMs
	srvIndex map[string]int         // server name → index in p.Servers
	used     map[string]bool        // planned addresses (allocation simulation)
}

// Build returns the deterministic plan for (seed, size).
func Build(seed uint64, size Size) (*Plan, error) {
	if _, err := ParseSize(string(size)); err != nil {
		return nil, err
	}
	b := &builder{
		p:        &Plan{Seed: seed, Size: size, Domain: demoDomain},
		seed:     seed,
		servers:  map[string]*serverSpec{},
		subnets:  map[string]*subnetSpec{},
		vmIndex:  map[string]int{},
		srvIndex: map[string]int{},
		used:     map[string]bool{},
	}
	servers, guests, pools := b.catalog()
	b.addLocations()
	b.addSubnets()
	for i := range servers {
		b.addServer(&servers[i])
	}
	b.addPools(pools)
	for i := range guests {
		b.addGuest(&guests[i])
	}
	b.addContainers()
	b.addAddresses(guests)
	b.addAttacks()
	b.computeLoads()
	b.computePoolUsage(pools)
	b.addBackups()
	b.addMonitors()
	b.addUsers()
	if err := Validate(b.p); err != nil {
		return nil, fmt.Errorf("seed: invalid plan: %w", err)
	}
	return b.p, nil
}

// catalog returns the catalog entries of the plan's size, plus the
// generated hypervisors of the large size.
func (b *builder) catalog() ([]serverSpec, []guestSpec, []poolSpec) {
	var servers []serverSpec
	for _, s := range serverCatalog {
		if b.p.Size.includes(s.min) {
			servers = append(servers, s)
		}
	}
	var guests []guestSpec
	for _, g := range guestCatalog {
		if b.p.Size.includes(g.min) {
			guests = append(guests, g)
		}
	}
	var pools []poolSpec
	for _, p := range poolCatalog {
		if b.p.Size.includes(p.min) {
			pools = append(pools, p)
		}
	}
	if b.p.Size == SizeLarge {
		s, g, p := largeExtras(b.seed)
		servers, guests, pools = append(servers, s...), append(guests, g...), append(pools, p...)
	}
	for i := range servers {
		b.servers[servers[i].name] = &servers[i]
	}
	// A shared storage of a cluster is reported by every node of the
	// cluster present at this size; others by the nodes listed.
	for i := range pools {
		var rep []string
		if host := b.servers[pools[i].host]; pools[i].shared && host != nil && host.cluster != "" {
			for _, s := range servers {
				if s.cluster == host.cluster {
					rep = append(rep, s.name)
				}
			}
		} else {
			for _, n := range pools[i].reporters {
				if b.servers[n] != nil {
					rep = append(rep, n)
				}
			}
		}
		pools[i].reporters = rep
	}
	return servers, guests, pools
}

func (b *builder) addLocations() {
	for _, l := range locationCatalog {
		b.p.Locations = append(b.p.Locations, Location{
			Key: l.key, Name: l.name, Kind: l.kind, Provider: l.provider, Address: l.address,
			City: l.city, Country: l.country, Notes: l.notes, Age: days(l.ageDays),
		})
	}
}

func (b *builder) addUsers() {
	b.p.Users = []User{
		{Username: "camille", Email: "camille.laurent@" + demoDomain, DisplayName: "Camille Laurent", Role: "operator"},
		{Username: "noah", Email: "noah.weber@" + demoDomain, DisplayName: "Noah Weber", Role: "viewer"},
	}
}

// dnsName is the FQDN of a host at a site.
func dnsName(name, site string) string { return name + "." + site + "." + demoDomain }

func days(n int) time.Duration { return time.Duration(n) * 24 * time.Hour }

// gib converts GiB to bytes.
func gib(n float64) int64 { return int64(n * (1 << 30)) }

// siteOf returns the location key of a server name.
func (b *builder) siteOf(server string) string {
	if s := b.servers[server]; s != nil {
		return s.site
	}
	return ""
}

// key helpers: stable identifiers of plan entities.
func serverKey(name string) string { return "srv:" + name }
func vmKey(name string) string     { return "vm:" + name }
func poolKey(host, name string) string {
	return "pool:" + host + ":" + name
}
func ctKey(host, name string) string { return "ct:" + host + ":" + name }
func itoa(n int) string              { return strconv.Itoa(n) }
