package proxmox

// GuestConfig is the subset of a VM or container configuration used by
// InfraDash, parsed from GET /nodes/{node}/{qemu|lxc}/{vmid}/config.
type GuestConfig struct {
	Name        string // qemu "name", lxc "hostname"
	Cores       int    // qemu: cores per socket (default 1); lxc: core limit, 0 = unlimited
	Sockets     int    // qemu: sockets (default 1); lxc: always 1
	MemoryBytes uint64 // configured memory (defaults to 512 MiB like Proxmox)
	OSType      string // qemu: l26, win11...; lxc: debian, ubuntu, alpine...
	Tags        []string
	Nets        []NetDevice
	Disks       []DiskDevice // attached volumes; CD-ROMs, empty drives and unusedN are excluded
	Template    bool
	Agent       bool // qemu: QEMU guest agent enabled in the config; lxc: false
}

// NetDevice is a guest network card (netN).
type NetDevice struct {
	Key    string // net0, net1...
	Model  string // qemu: virtio, e1000...; lxc: veth
	MAC    string // lower-case colon form, "" when absent
	Bridge string // vmbr0...
}

// DiskDevice is a guest disk or mount point.
type DiskDevice struct {
	Key       string // scsi0, virtio1, efidisk0, rootfs, mp0...
	Volume    string // volume id ("local-lvm:vm-100-disk-0") or host path for pass-through/bind mounts
	Storage   string // storage id, "" for host paths (pass-through disks, bind mounts)
	SizeBytes uint64 // 0 when the config has no size
}

// CPUs returns the number of vCPUs (cores x sockets), 0 when unknown/unlimited.
func (g *GuestConfig) CPUs() int {
	if g.Cores <= 0 {
		return 0
	}
	if g.Sockets <= 0 {
		return g.Cores
	}
	return g.Cores * g.Sockets
}

const (
	mib                = 1 << 20
	defaultMemoryMiB   = 512
	defaultQemuCores   = 1
	defaultQemuSockets = 1
)

// parseQemuConfig interprets a flattened qemu config.
func parseQemuConfig(cfg map[string]string) *GuestConfig {
	g := &GuestConfig{
		Name:        cfg["name"],
		Cores:       positiveIntOr(cfg["cores"], defaultQemuCores),
		Sockets:     positiveIntOr(cfg["sockets"], defaultQemuSockets),
		MemoryBytes: qemuMemoryBytes(cfg["memory"]),
		OSType:      cfg["ostype"],
		Tags:        splitTags(cfg["tags"]),
		Template:    parseBoolString(cfg["template"]),
		Agent:       parseBoolString(parsePropString(cfg["agent"], "enabled").value("enabled")),
	}
	g.Nets = parseNets(cfg, parseQemuNet)
	g.Disks = parseDisks(cfg, isQemuDiskKey, qemuDiskRank, parseQemuDisk)
	return g
}

// parseLXCConfig interprets a flattened container config.
func parseLXCConfig(cfg map[string]string) *GuestConfig {
	g := &GuestConfig{
		Name:        cfg["hostname"],
		Cores:       positiveIntOr(cfg["cores"], 0),
		Sockets:     1,
		MemoryBytes: uint64(positiveIntOr(cfg["memory"], defaultMemoryMiB)) * mib,
		OSType:      cfg["ostype"],
		Tags:        splitTags(cfg["tags"]),
		Template:    parseBoolString(cfg["template"]),
	}
	g.Nets = parseNets(cfg, parseLXCNet)
	g.Disks = parseDisks(cfg, isLXCDiskKey, lxcDiskRank, parseLXCDisk)
	return g
}

// qemuMemoryBytes parses "memory", a property string "[current=]<MiB>" since
// PVE 8.1 (a plain integer before).
func qemuMemoryBytes(v string) uint64 {
	cur := parsePropString(v, "current").value("current")
	return uint64(positiveIntOr(cur, defaultMemoryMiB)) * mib
}

// positiveIntOr parses a positive integer (numeric strings such as "2" or
// "2.0" included), returning def when absent or invalid.
func positiveIntOr(s string, def int) int {
	v := parseNumberString(s)
	if v < 1 || v > 1<<30 {
		return def
	}
	return int(v)
}
