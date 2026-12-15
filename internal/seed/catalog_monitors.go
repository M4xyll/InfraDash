package seed

import "time"

// monitorSpec is an active check of the catalog. Its target is derived from
// the asset's address (see monitorTarget) so live mode can serve it.
type monitorSpec struct {
	min              Size
	name, asset, typ string
	port             int
	scheme, path, kw string
	expected         string
	interval         int
	latency          float64 // typical latency, ms
	downFor          time.Duration
	failError        string
	flap             *Flap
	unreachable      bool // target the asset's real (documentation) address: never answers
}

var monitorCatalog = []monitorSpec{
	{min: SizeSmall, name: "pve-par-01 ping", asset: "pve-par-01", typ: "icmp", interval: 30, latency: 0.9},
	{min: SizeMedium, name: "pve-par-02 ping", asset: "pve-par-02", typ: "icmp", interval: 30, latency: 0.9},
	{min: SizeMedium, name: "pve-par-03 ping", asset: "pve-par-03", typ: "icmp", interval: 30, latency: 1.1},
	{min: SizeSmall, name: "edge-par-01 ping", asset: "edge-par-01", typ: "icmp", interval: 30, latency: 0.8},
	{min: SizeMedium, name: "pve-fra-01 ping", asset: "pve-fra-01", typ: "icmp", interval: 30, latency: 9.6},
	{min: SizeSmall, name: "kvm-fra-01 ping", asset: "kvm-fra-01", typ: "icmp", interval: 30, latency: 9.8},
	{min: SizeSmall, name: "pve-home-01 ping (VPN)", asset: "pve-home-01", typ: "icmp", interval: 60, latency: 14.5},
	{min: SizeSmall, name: "vps-legacy-07 ping", asset: "vps-legacy-07", typ: "icmp", interval: 60, latency: 10.4,
		unreachable: true, downFor: 26 * time.Hour, failError: "no echo reply received within 2000 ms"},

	{min: SizeSmall, name: "db-primary postgres", asset: "db-primary", typ: "tcp", port: 5432, interval: 30, latency: 0.6},
	{min: SizeMedium, name: "db-replica postgres", asset: "db-replica", typ: "tcp", port: 5432, interval: 30, latency: 0.6},
	{min: SizeMedium, name: "redis-01", asset: "redis-01", typ: "tcp", port: 6379, interval: 30, latency: 0.4,
		flap: &Flap{Every: 47 * time.Minute, Down: 2 * time.Minute, Offset: 31 * time.Minute}},
	{min: SizeMedium, name: "mail-01 SMTP", asset: "mail-01", typ: "tcp", port: 2525, interval: 30, latency: 1.8,
		downFor: 3*time.Hour + 10*time.Minute, failError: "dial: connect: connection refused"},
	{min: SizeMedium, name: "git-01 SSH", asset: "git-01", typ: "tcp", port: 2222, interval: 60, latency: 1.2},
	{min: SizeSmall, name: "pve-par-01 web UI", asset: "pve-par-01", typ: "tcp", port: 8006, interval: 60, latency: 1.1},
	{min: SizeSmall, name: "pbs-par-01 API", asset: "pbs-par-01", typ: "tcp", port: 8007, interval: 60, latency: 1.0},
	{min: SizeMedium, name: "kafka-01 broker", asset: "kafka-01", typ: "tcp", port: 9092, interval: 30, latency: 9.9},
	{min: SizeMedium, name: "elastic-01 HTTP", asset: "elastic-01", typ: "tcp", port: 9200, interval: 30, latency: 10.1},

	{min: SizeSmall, name: "web-01 shop", asset: "web-01", typ: "http", scheme: "https", port: 8443, path: "/", kw: "Acme Shop", interval: 30, latency: 48},
	{min: SizeMedium, name: "web-02 shop", asset: "web-02", typ: "http", scheme: "https", port: 8443, path: "/", kw: "Acme Shop", interval: 30, latency: 51},
	{min: SizeMedium, name: "web-03 shop", asset: "web-03", typ: "http", scheme: "https", port: 8443, path: "/", kw: "Acme Shop", interval: 30, latency: 55,
		flap: &Flap{Every: 23 * time.Minute, Down: 3 * time.Minute, Offset: 9 * time.Minute}},
	{min: SizeMedium, name: "git-01 Gitea", asset: "git-01", typ: "http", scheme: "http", port: 3000, path: "/api/healthz", kw: "pass", interval: 60, latency: 22},
	{min: SizeMedium, name: "mon-01 Grafana", asset: "mon-01", typ: "http", scheme: "http", port: 3000, path: "/api/health", kw: "ok", interval: 60, latency: 15},
	{min: SizeMedium, name: "minio-01 health", asset: "minio-01", typ: "http", scheme: "http", port: 9000, path: "/minio/health/live", interval: 30, latency: 6},
	{min: SizeSmall, name: "acme-shop storefront", asset: "vps-acme-shop", typ: "http", scheme: "https", port: 8443, path: "/", kw: "WooCommerce", interval: 60, latency: 140},
	{min: SizeSmall, name: "Home Assistant", asset: "homeassistant", typ: "http", scheme: "http", port: 8123, path: "/manifest.json", kw: "Home Assistant", interval: 60, latency: 35},
	{min: SizeMedium, name: "Nextcloud status", asset: "nextcloud", typ: "http", scheme: "https", port: 8443, path: "/status.php", kw: "installed", interval: 120, latency: 95},
}

// attackSpec is a DDoS attack of the catalog (targets by asset name; the
// address is the asset's public IPv4).
type attackSpec struct {
	min    Size
	asset  string
	vector string
	gbps   float64
	mpps   float64
	ago    time.Duration
	dur    time.Duration
	active bool
}

// attackVectors are typical mitigation labels.
var attackVectors = []string{
	"UDP flood", "SYN flood", "DNS amplification", "NTP amplification", "ACK flood",
	"Memcached amplification", "GRE flood", "CLDAP reflection", "TCP RST flood", "SSDP amplification",
}

// attackTargets are the usual victims, with their relative weight.
var attackTargets = []struct {
	asset  string
	weight int
}{
	{"edge-par-01", 6}, {"web-01", 3}, {"web-02", 2}, {"dns-01", 3}, {"vps-acme-shop", 2},
	{"matrix-01", 1}, {"mail-01", 1}, {"vps-orbit-api", 1}, {"dns-02", 1},
}

// activeAttack is the attack in progress when the plan is applied.
var activeAttack = attackSpec{min: SizeSmall, asset: "web-01", vector: "UDP flood", gbps: 12.4, mpps: 2.9,
	ago: 14 * time.Minute, active: true}
