package seed

import "time"

// subnetSpec is an IPAM subnet of the catalog.
type subnetSpec struct {
	min                     Size
	key, cidr, name, desc   string
	site, routedTo, gateway string
	vlan                    int
	dns                     []string
	public                  bool
	tags                    []string
}

// The demo only uses documentation and private ranges (RFC 5737, 3849,
// 1918): nothing it creates points at somebody else's network.
var subnetCatalog = []subnetSpec{
	{min: SizeSmall, key: "par-pub4", cidr: "203.0.113.0/24", name: "Paris public", site: "par", gateway: "203.0.113.254",
		dns: []string{"203.0.113.53", "203.0.113.54"}, public: true, tags: []string{"public", "par"},
		desc: "Main public /24 announced by Hexaplex in PAR-2."},
	{min: SizeSmall, key: "par-fo-1", cidr: "192.0.2.8/29", name: "Failover pve-par-01", site: "par", routedTo: "pve-par-01",
		public: true, tags: []string{"public", "failover"}, desc: "Failover block routed to pve-par-01."},
	{min: SizeMedium, key: "par-fo-2", cidr: "192.0.2.16/29", name: "Failover pve-par-02", site: "par", routedTo: "pve-par-02",
		public: true, tags: []string{"public", "failover"}, desc: "Failover block routed to pve-par-02."},
	{min: SizeSmall, key: "par-fo-3", cidr: "192.0.2.24/29", name: "Failover edge-par-01", site: "par", routedTo: "edge-par-01",
		public: true, tags: []string{"public", "failover"}, desc: "Failover block for the edge VIPs."},
	{min: SizeSmall, key: "par-pub6", cidr: "2001:db8:10::/64", name: "Paris IPv6", site: "par", gateway: "2001:db8:10::1",
		public: true, tags: []string{"public", "ipv6", "par"}},
	{min: SizeSmall, key: "par-prod", cidr: "10.10.0.0/24", name: "par-prod", site: "par", gateway: "10.10.0.1", vlan: 10,
		dns: []string{"10.10.0.53"}, tags: []string{"private", "prod"}, desc: "Production VLAN (vmbr1)."},
	{min: SizeMedium, key: "par-k8s", cidr: "10.10.1.0/24", name: "par-k8s", site: "par", gateway: "10.10.1.1", vlan: 11,
		dns: []string{"10.10.0.53"}, tags: []string{"private", "k8s"}, desc: "Kubernetes nodes."},
	{min: SizeMedium, key: "par-ceph", cidr: "10.10.2.0/24", name: "par-ceph", site: "par", vlan: 12,
		tags: []string{"private", "storage"}, desc: "Ceph public/cluster network (no gateway)."},
	{min: SizeSmall, key: "fra-pub4", cidr: "198.51.100.32/27", name: "Frankfurt public", site: "fra", gateway: "198.51.100.62",
		dns: []string{"203.0.113.53", "203.0.113.54"}, public: true, tags: []string{"public", "fra"}, desc: "Transit /27, customer VPS addresses."},
	{min: SizeMedium, key: "fra-fo-1", cidr: "198.51.100.8/29", name: "Failover kvm-fra-02", site: "fra", routedTo: "kvm-fra-02",
		public: true, tags: []string{"public", "failover"}, desc: "Routed block for the VDS platform."},
	{min: SizeSmall, key: "fra-pub6", cidr: "2001:db8:20::/64", name: "Frankfurt IPv6", site: "fra", gateway: "2001:db8:20::1",
		public: true, tags: []string{"public", "ipv6", "fra"}},
	{min: SizeSmall, key: "fra-prod", cidr: "10.20.0.0/24", name: "fra-prod", site: "fra", gateway: "10.20.0.1", vlan: 20,
		dns: []string{"10.10.0.53"}, tags: []string{"private", "prod"}},
	{min: SizeSmall, key: "home-lan", cidr: "10.30.0.0/24", name: "Home LAN", site: "home", gateway: "10.30.0.1",
		dns: []string{"10.30.0.53"}, tags: []string{"private", "homelab"}, desc: "Flat home network, DHCP from .100 to .199."},
	{min: SizeLarge, key: "par-apps", cidr: "10.10.8.0/22", name: "par-apps", site: "par", gateway: "10.10.8.1", vlan: 18,
		dns: []string{"10.10.0.53"}, tags: []string{"private", "apps"}, desc: "Application VMs of the extended cluster."},
	{min: SizeLarge, key: "fra-apps", cidr: "10.20.8.0/22", name: "fra-apps", site: "fra", gateway: "10.20.8.1", vlan: 28,
		dns: []string{"10.10.0.53"}, tags: []string{"private", "apps"}},
}

// extraAddressSpec is a manual IPAM row that is not an interface address:
// reservations, VIPs, DHCP leases.
type extraAddressSpec struct {
	min           Size
	ip, status    string
	asset         string // optional server/VM name
	dns, desc     string
	reservedUntil time.Duration
}

var extraAddressCatalog = []extraAddressSpec{
	{min: SizeSmall, ip: "10.10.0.100", status: "reserved", dns: "haproxy-vip.par.acme.example", desc: "Keepalived VIP of the internal load balancer"},
	{min: SizeMedium, ip: "10.10.1.100", status: "reserved", dns: "k8s-api.par.acme.example", desc: "Kubernetes API VIP (kube-vip)"},
	{min: SizeMedium, ip: "10.10.0.40", status: "reserved", dns: "db.par.acme.example", desc: "Patroni leader VIP"},
	{min: SizeSmall, ip: "203.0.113.40", status: "reserved", desc: "Reserved for web-04", reservedUntil: 21 * 24 * time.Hour},
	{min: SizeMedium, ip: "203.0.113.41", status: "reserved", desc: "Reserved for web-05", reservedUntil: 21 * 24 * time.Hour},
	{min: SizeMedium, ip: "203.0.113.42", status: "reserved", desc: "Reserved for the new mail relay"},
	{min: SizeSmall, ip: "192.0.2.25", status: "assigned", asset: "edge-par-01", dns: "shop.acme.example", desc: "Shop VIP (Traefik)"},
	{min: SizeSmall, ip: "192.0.2.26", status: "assigned", asset: "edge-par-01", dns: "api.acme.example", desc: "API VIP (Traefik)"},
	{min: SizeMedium, ip: "192.0.2.27", status: "assigned", asset: "edge-par-01", dns: "status.acme.example", desc: "Status page VIP"},
	{min: SizeSmall, ip: "198.51.100.50", status: "reserved", desc: "Customer onboarding pool", reservedUntil: 14 * 24 * time.Hour},
	{min: SizeMedium, ip: "198.51.100.51", status: "reserved", desc: "Customer onboarding pool", reservedUntil: 14 * 24 * time.Hour},
	{min: SizeMedium, ip: "198.51.100.52", status: "reserved", desc: "Customer onboarding pool", reservedUntil: 14 * 24 * time.Hour},
	{min: SizeMedium, ip: "10.20.0.100", status: "reserved", desc: "Future Elasticsearch coordinator"},
	{min: SizeSmall, ip: "10.30.0.2", status: "reserved", dns: "ap-living.home.arpa", desc: "UniFi access point (living room), static"},
	{min: SizeMedium, ip: "10.30.0.3", status: "reserved", dns: "ap-office.home.arpa", desc: "UniFi access point (office), static"},
	{min: SizeMedium, ip: "10.30.0.5", status: "reserved", dns: "printer.home.arpa", desc: "Printer (static lease)"},
}

// rangeSpec is a block of consecutive manual rows (address pools).
type rangeSpec struct {
	min    Size
	from   string
	count  int
	status string
	desc   string
}

var rangeCatalog = []rangeSpec{
	{min: SizeMedium, from: "10.10.1.200", count: 20, status: "reserved", desc: "MetalLB pool (Kubernetes LoadBalancer services)"},
	{min: SizeSmall, from: "203.0.113.100", count: 8, status: "reserved", desc: "Anycast DNS migration"},
}

// dhcpLeases is the number of DHCP rows of the home LAN per size.
func dhcpLeases(s Size) int {
	switch s {
	case SizeSmall:
		return 6
	case SizeMedium:
		return 18
	default:
		return 40
	}
}

// dhcpClients names the home DHCP leases.
var dhcpClients = []string{
	"macbook-julie", "iphone-julie", "pixel-thomas", "thinkpad-thomas", "ipad-kids", "switch-kids",
	"tv-living", "chromecast", "sonos-kitchen", "sonos-living", "roborock", "hue-bridge",
	"ring-doorbell", "netatmo", "kindle", "ps5", "steamdeck", "garmin-watch", "work-laptop",
	"tado-bridge", "shelly-1", "shelly-2", "shelly-3", "esp-garden", "esp-garage",
}
