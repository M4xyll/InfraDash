package seed

// guestSpec is a VM of the catalog. Proxmox guests (kind qemu/lxc) are
// discovered through their node's agent; vps/vds are customer machines on
// the KVM hosts, declared through the API, their public address taken with
// the IPAM allocate endpoint from allocFrom.
type guestSpec struct {
	min                    Size
	host, name, kind, role string
	vmid                   int
	cpus, memGiB, diskGiB  int
	pool                   string // storage name of the main disk
	dataPool               string // optional second disk
	dataGiB                int
	priv4, pub4, pub6      string
	allocFrom              string // subnet key (manual VPS/VDS)
	stopped                bool
	agent, docker          bool
	maintenance            bool
	ostype, os             string
	tags                   []string
	desc, customer         string
	costCents              int
	ageDays                int
}

var guestCatalog = []guestSpec{
	// pve-par-01
	{min: SizeSmall, host: "pve-par-01", name: "web-01", kind: "qemu", role: "web", vmid: 101, cpus: 4, memGiB: 8, diskGiB: 60, pool: "ceph-vm",
		priv4: "10.10.0.21", pub4: "203.0.113.31", pub6: "2001:db8:10::31", agent: true, docker: true, ostype: "l26",
		tags: []string{"web", "prod"}, desc: "Shop front (nginx + PHP-FPM).", ageDays: 420},
	{min: SizeMedium, host: "pve-par-01", name: "web-02", kind: "qemu", role: "web", vmid: 102, cpus: 4, memGiB: 8, diskGiB: 60, pool: "ceph-vm",
		priv4: "10.10.0.22", pub4: "203.0.113.32", pub6: "2001:db8:10::32", agent: true, docker: true, ostype: "l26",
		tags: []string{"web", "prod"}, desc: "Shop front (nginx + PHP-FPM).", ageDays: 420},
	{min: SizeSmall, host: "pve-par-01", name: "db-primary", kind: "qemu", role: "db", vmid: 103, cpus: 16, memGiB: 64, diskGiB: 80, pool: "ceph-vm",
		dataPool: "ceph-vm", dataGiB: 500, priv4: "10.10.0.41", agent: true, ostype: "l26",
		tags: []string{"db", "postgres", "prod"}, desc: "PostgreSQL 16 primary (Patroni).", ageDays: 400},
	{min: SizeMedium, host: "pve-par-01", name: "redis-01", kind: "qemu", role: "cache", vmid: 104, cpus: 4, memGiB: 16, diskGiB: 40, pool: "local-lvm",
		priv4: "10.10.0.45", ostype: "l26", tags: []string{"cache", "prod"}, desc: "Redis 7 (sessions, queues).", ageDays: 380},
	{min: SizeMedium, host: "pve-par-01", name: "k8s-master-1", kind: "qemu", role: "k8s-master", vmid: 105, cpus: 4, memGiB: 8, diskGiB: 80, pool: "ceph-vm",
		priv4: "10.10.1.11", ostype: "l26", tags: []string{"k8s", "prod"}, desc: "Kubernetes control plane (k3s).", ageDays: 300},
	{min: SizeSmall, host: "pve-par-01", name: "vpn-01", kind: "lxc", role: "vpn", vmid: 106, cpus: 1, memGiB: 1, diskGiB: 8, pool: "local-lvm",
		priv4: "10.10.0.5", pub4: "203.0.113.27", ostype: "debian", tags: []string{"vpn", "infra"}, desc: "WireGuard hub (offices and home lab).", ageDays: 700},
	{min: SizeSmall, host: "pve-par-01", name: "dns-01", kind: "lxc", role: "dns", vmid: 107, cpus: 1, memGiB: 1, diskGiB: 8, pool: "local-lvm",
		priv4: "10.10.0.53", pub4: "203.0.113.53", pub6: "2001:db8:10::53", ostype: "debian", tags: []string{"dns", "infra"},
		desc: "Authoritative DNS (Knot) + resolver.", ageDays: 700},
	{min: SizeMedium, host: "pve-par-01", name: "erp-01", kind: "qemu", role: "app", vmid: 108, cpus: 8, memGiB: 32, diskGiB: 200, pool: "ceph-vm",
		priv4: "10.10.0.60", pub4: "192.0.2.9", ostype: "l26", tags: []string{"erp", "prod"}, desc: "Odoo ERP (failover IP).", ageDays: 250},

	// pve-par-02
	{min: SizeMedium, host: "pve-par-02", name: "web-03", kind: "qemu", role: "web", vmid: 110, cpus: 4, memGiB: 8, diskGiB: 60, pool: "ceph-vm",
		priv4: "10.10.0.23", pub4: "203.0.113.33", pub6: "2001:db8:10::33", agent: true, docker: true, ostype: "l26",
		tags: []string{"web", "prod"}, desc: "Shop front (nginx + PHP-FPM).", ageDays: 120},
	{min: SizeMedium, host: "pve-par-02", name: "db-replica", kind: "qemu", role: "db", vmid: 111, cpus: 16, memGiB: 64, diskGiB: 80, pool: "ceph-vm",
		dataPool: "ceph-vm", dataGiB: 500, priv4: "10.10.0.42", agent: true, ostype: "l26",
		tags: []string{"db", "postgres", "prod"}, desc: "PostgreSQL 16 streaming replica (Patroni).", ageDays: 400},
	{min: SizeMedium, host: "pve-par-02", name: "k8s-master-2", kind: "qemu", role: "k8s-master", vmid: 112, cpus: 4, memGiB: 8, diskGiB: 80, pool: "ceph-vm",
		priv4: "10.10.1.12", ostype: "l26", tags: []string{"k8s", "prod"}, desc: "Kubernetes control plane (k3s).", ageDays: 300},
	{min: SizeMedium, host: "pve-par-02", name: "k8s-worker-1", kind: "qemu", role: "k8s-worker", vmid: 113, cpus: 8, memGiB: 32, diskGiB: 120, pool: "ceph-vm",
		priv4: "10.10.1.21", ostype: "l26", tags: []string{"k8s", "prod"}, desc: "Kubernetes worker.", ageDays: 300},
	{min: SizeMedium, host: "pve-par-02", name: "k8s-worker-2", kind: "qemu", role: "k8s-worker", vmid: 114, cpus: 8, memGiB: 32, diskGiB: 120, pool: "ceph-vm",
		priv4: "10.10.1.22", ostype: "l26", tags: []string{"k8s", "prod"}, desc: "Kubernetes worker.", ageDays: 300},
	{min: SizeMedium, host: "pve-par-02", name: "k8s-worker-3", kind: "qemu", role: "k8s-worker", vmid: 115, cpus: 8, memGiB: 32, diskGiB: 120, pool: "ceph-vm",
		priv4: "10.10.1.23", ostype: "l26", maintenance: true, tags: []string{"k8s", "prod"},
		desc: "Kubernetes worker, drained for a kernel upgrade.", ageDays: 300},
	{min: SizeMedium, host: "pve-par-02", name: "minio-01", kind: "qemu", role: "storage", vmid: 116, cpus: 8, memGiB: 32, diskGiB: 40, pool: "local-lvm",
		dataPool: "local-lvm", dataGiB: 1200, priv4: "10.10.0.70", pub4: "192.0.2.17", agent: true, docker: true, ostype: "l26",
		tags: []string{"s3", "storage"}, desc: "MinIO object storage (app uploads, Loki chunks).", ageDays: 330},
	{min: SizeMedium, host: "pve-par-02", name: "mon-01", kind: "qemu", role: "mon", vmid: 117, cpus: 4, memGiB: 16, diskGiB: 200, pool: "ceph-vm",
		priv4: "10.10.0.80", pub4: "192.0.2.18", agent: true, docker: true, ostype: "l26",
		tags: []string{"monitoring", "infra"}, desc: "Prometheus, Grafana, Loki.", ageDays: 500},

	// pve-par-03
	{min: SizeMedium, host: "pve-par-03", name: "mail-01", kind: "qemu", role: "mail", vmid: 120, cpus: 4, memGiB: 16, diskGiB: 250, pool: "ceph-vm",
		priv4: "10.10.0.25", pub4: "203.0.113.25", pub6: "2001:db8:10::25", agent: true, docker: true, ostype: "l26",
		tags: []string{"mail", "prod"}, desc: "mailcow (SMTP, IMAP, webmail).", ageDays: 610},
	{min: SizeMedium, host: "pve-par-03", name: "git-01", kind: "qemu", role: "git", vmid: 121, cpus: 4, memGiB: 16, diskGiB: 300, pool: "ceph-vm",
		priv4: "10.10.0.26", pub4: "203.0.113.26", pub6: "2001:db8:10::26", agent: true, docker: true, ostype: "l26",
		tags: []string{"git", "dev"}, desc: "Gitea + Actions runner.", ageDays: 590},
	{min: SizeMedium, host: "pve-par-03", name: "ci-runner-1", kind: "qemu", role: "ci", vmid: 122, cpus: 8, memGiB: 16, diskGiB: 150, pool: "local-lvm",
		priv4: "10.10.0.31", agent: true, docker: true, ostype: "l26", tags: []string{"ci", "dev"}, desc: "CI runner (Docker-in-Docker, BuildKit).", ageDays: 200},
	{min: SizeMedium, host: "pve-par-03", name: "ci-runner-2", kind: "qemu", role: "ci", vmid: 123, cpus: 8, memGiB: 16, diskGiB: 150, pool: "local-lvm",
		priv4: "10.10.0.32", agent: true, docker: true, ostype: "l26", tags: []string{"ci", "dev"}, desc: "CI runner (Docker-in-Docker, BuildKit).", ageDays: 200},
	{min: SizeMedium, host: "pve-par-03", name: "dns-02", kind: "lxc", role: "dns", vmid: 124, cpus: 1, memGiB: 1, diskGiB: 8, pool: "local-lvm",
		priv4: "10.10.0.54", pub4: "203.0.113.54", pub6: "2001:db8:10::54", ostype: "debian", tags: []string{"dns", "infra"},
		desc: "Authoritative DNS (Knot) secondary.", ageDays: 700},
	{min: SizeMedium, host: "pve-par-03", name: "staging-web", kind: "qemu", role: "web", vmid: 125, cpus: 2, memGiB: 4, diskGiB: 40, pool: "local-lvm",
		stopped: true, ostype: "l26", tags: []string{"web", "staging"}, desc: "Staging shop, started on demand.", ageDays: 150},
	{min: SizeMedium, host: "pve-par-03", name: "k8s-master-3", kind: "qemu", role: "k8s-master", vmid: 126, cpus: 4, memGiB: 8, diskGiB: 80, pool: "ceph-vm",
		priv4: "10.10.1.13", ostype: "l26", tags: []string{"k8s", "prod"}, desc: "Kubernetes control plane (k3s).", ageDays: 300},
	{min: SizeMedium, host: "pve-par-03", name: "wiki-01", kind: "lxc", role: "app", vmid: 127, cpus: 2, memGiB: 4, diskGiB: 30, pool: "local-lvm",
		priv4: "10.10.0.90", ostype: "debian", tags: []string{"docs", "internal"}, desc: "BookStack (internal documentation).", ageDays: 480},

	// pve-fra-01 (standalone)
	{min: SizeMedium, host: "pve-fra-01", name: "elastic-01", kind: "qemu", role: "search", vmid: 100, cpus: 8, memGiB: 64, diskGiB: 60, pool: "local-zfs",
		dataPool: "local-zfs", dataGiB: 1000, priv4: "10.20.0.21", ostype: "l26", tags: []string{"search", "prod"}, desc: "Elasticsearch data node.", ageDays: 280},
	{min: SizeMedium, host: "pve-fra-01", name: "elastic-02", kind: "qemu", role: "search", vmid: 101, cpus: 8, memGiB: 64, diskGiB: 60, pool: "local-zfs",
		dataPool: "local-zfs", dataGiB: 1000, priv4: "10.20.0.22", ostype: "l26", tags: []string{"search", "prod"}, desc: "Elasticsearch data node.", ageDays: 280},
	{min: SizeMedium, host: "pve-fra-01", name: "kafka-01", kind: "qemu", role: "queue", vmid: 102, cpus: 4, memGiB: 16, diskGiB: 300, pool: "local-zfs",
		priv4: "10.20.0.31", ostype: "l26", tags: []string{"kafka", "prod"}, desc: "Kafka broker (KRaft).", ageDays: 260},
	{min: SizeMedium, host: "pve-fra-01", name: "kafka-02", kind: "qemu", role: "queue", vmid: 103, cpus: 4, memGiB: 16, diskGiB: 300, pool: "local-zfs",
		priv4: "10.20.0.32", ostype: "l26", tags: []string{"kafka", "prod"}, desc: "Kafka broker (KRaft).", ageDays: 260},
	{min: SizeMedium, host: "pve-fra-01", name: "matrix-01", kind: "lxc", role: "chat", vmid: 104, cpus: 2, memGiB: 4, diskGiB: 50, pool: "local-zfs",
		priv4: "10.20.0.41", pub4: "198.51.100.41", ostype: "debian", tags: []string{"chat"}, desc: "Matrix Synapse homeserver.", ageDays: 190},
	{min: SizeMedium, host: "pve-fra-01", name: "jitsi-01", kind: "qemu", role: "video", vmid: 105, cpus: 4, memGiB: 8, diskGiB: 40, pool: "local-zfs",
		priv4: "10.20.0.42", pub4: "198.51.100.42", ostype: "l26", tags: []string{"video"}, desc: "Jitsi Meet.", ageDays: 190},
	{min: SizeMedium, host: "pve-fra-01", name: "sentry-01", kind: "qemu", role: "app", vmid: 106, cpus: 8, memGiB: 32, diskGiB: 200, pool: "local-zfs",
		priv4: "10.20.0.43", ostype: "l26", tags: []string{"observability"}, desc: "Self-hosted Sentry.", ageDays: 160},

	// kvm-fra-01: customer VPS (manual).
	{min: SizeSmall, host: "kvm-fra-01", name: "vps-acme-shop", kind: "vps", role: "shop", cpus: 4, memGiB: 8, diskGiB: 160, pool: "vg-vps",
		allocFrom: "fra-pub4", agent: true, docker: true, os: "Ubuntu 24.04 LTS", customer: "Acme Shop", costCents: 2400,
		tags: []string{"customer", "vps"}, desc: "WooCommerce shop (managed).", ageDays: 330},
	{min: SizeMedium, host: "kvm-fra-01", name: "vps-lumiere-blog", kind: "vps", role: "generic", cpus: 2, memGiB: 4, diskGiB: 80, pool: "vg-vps",
		allocFrom: "fra-pub4", os: "Debian 12", customer: "Lumière Studio", costCents: 1200, tags: []string{"customer", "vps"}, ageDays: 280},
	{min: SizeSmall, host: "kvm-fra-01", name: "vps-orbit-api", kind: "vps", role: "generic", cpus: 4, memGiB: 8, diskGiB: 120, pool: "vg-vps",
		allocFrom: "fra-pub4", agent: true, os: "Ubuntu 22.04 LTS", customer: "Orbit Labs", costCents: 2400, tags: []string{"customer", "vps"}, ageDays: 240},
	{min: SizeMedium, host: "kvm-fra-01", name: "vps-kappa-erp", kind: "vps", role: "app", cpus: 8, memGiB: 16, diskGiB: 320, pool: "vg-vps",
		allocFrom: "fra-pub4", os: "Windows Server 2022", customer: "Kappa Industrie", costCents: 6900, tags: []string{"customer", "vps", "windows"}, ageDays: 200},
	{min: SizeMedium, host: "kvm-fra-01", name: "vps-nordwind-git", kind: "vps", role: "git", cpus: 2, memGiB: 4, diskGiB: 120, pool: "vg-vps",
		allocFrom: "fra-pub4", os: "Debian 12", customer: "Nordwind GmbH", costCents: 1200, tags: []string{"customer", "vps"}, ageDays: 150},
	{min: SizeSmall, host: "kvm-fra-01", name: "vps-legacy-07", kind: "vps", role: "generic", cpus: 1, memGiB: 2, diskGiB: 40, pool: "vg-vps",
		allocFrom: "fra-pub4", os: "CentOS 7", customer: "Duval & Fils", costCents: 600, tags: []string{"customer", "vps", "eol"},
		desc: "End-of-life OS, migration pending.", ageDays: 1200},
	{min: SizeMedium, host: "kvm-fra-01", name: "vps-zenith-vpn", kind: "vps", role: "vpn", cpus: 1, memGiB: 1, diskGiB: 20, pool: "vg-vps",
		allocFrom: "fra-pub4", os: "Alpine Linux 3.20", customer: "Zenith Conseil", costCents: 500, tags: []string{"customer", "vps"}, ageDays: 90},

	// kvm-fra-02: customer VDS (manual), failover block.
	{min: SizeMedium, host: "kvm-fra-02", name: "vds-cobalt-01", kind: "vds", role: "app", cpus: 16, memGiB: 64, diskGiB: 800, pool: "nvme-vds",
		allocFrom: "fra-fo-1", os: "Ubuntu 24.04 LTS", customer: "Cobalt Analytics", costCents: 18900, tags: []string{"customer", "vds"}, ageDays: 180},
	{min: SizeMedium, host: "kvm-fra-02", name: "vds-orion-01", kind: "vds", role: "k8s-worker", cpus: 12, memGiB: 48, diskGiB: 600, pool: "nvme-vds",
		allocFrom: "fra-fo-1", os: "Debian 12", customer: "Orion Games", costCents: 14900, tags: []string{"customer", "vds"}, ageDays: 120},
	{min: SizeMedium, host: "kvm-fra-02", name: "vds-nimbus-01", kind: "vds", role: "app", cpus: 8, memGiB: 32, diskGiB: 400, pool: "nvme-vds",
		allocFrom: "fra-fo-1", os: "Rocky Linux 9", customer: "Nimbus Media", costCents: 9900, tags: []string{"customer", "vds"}, ageDays: 60},

	// pve-home-01 (standalone)
	{min: SizeSmall, host: "pve-home-01", name: "homeassistant", kind: "qemu", role: "home", vmid: 100, cpus: 2, memGiB: 4, diskGiB: 32, pool: "local-lvm",
		priv4: "10.30.0.40", ostype: "l26", tags: []string{"homelab", "domotics"}, desc: "Home Assistant OS.", ageDays: 800},
	{min: SizeSmall, host: "pve-home-01", name: "plex", kind: "lxc", role: "media", vmid: 101, cpus: 4, memGiB: 8, diskGiB: 40, pool: "local-lvm",
		priv4: "10.30.0.41", ostype: "ubuntu", tags: []string{"homelab", "media"}, desc: "Plex Media Server (media on nas-01).", ageDays: 760},
	{min: SizeMedium, host: "pve-home-01", name: "nextcloud", kind: "lxc", role: "app", vmid: 102, cpus: 2, memGiB: 4, diskGiB: 30, pool: "local-lvm",
		dataPool: "tank-nfs", dataGiB: 500, priv4: "10.30.0.42", ostype: "debian", tags: []string{"homelab", "files"}, desc: "Nextcloud (family files).", ageDays: 700},
	{min: SizeSmall, host: "pve-home-01", name: "pihole", kind: "lxc", role: "dns", vmid: 103, cpus: 1, memGiB: 1, diskGiB: 8, pool: "local-lvm",
		priv4: "10.30.0.53", ostype: "debian", tags: []string{"homelab", "dns"}, desc: "Pi-hole (LAN DNS + ad blocking).", ageDays: 900},
	{min: SizeMedium, host: "pve-home-01", name: "dev-box", kind: "qemu", role: "dev", vmid: 104, cpus: 8, memGiB: 16, diskGiB: 100, pool: "local-lvm",
		stopped: true, ostype: "l26", tags: []string{"homelab", "dev"}, desc: "Throwaway development VM.", ageDays: 45},
}

// dockerRoleOf returns the role whose containers a Docker host runs.
func dockerRoleOf(roleName string) []containerSpec { return role(roleName).containers }
