package proxmox

import (
	"regexp"
	"strings"
)

// Config keys holding disks and network cards.
var (
	qemuDiskKeyPattern = regexp.MustCompile(`^(?:scsi|virtio|sata|ide)[0-9]+$|^efidisk0$|^tpmstate0$`)
	lxcDiskKeyPattern  = regexp.MustCompile(`^rootfs$|^mp[0-9]+$`)
	netKeyPattern      = regexp.MustCompile(`^net[0-9]+$`)

	qemuDiskRank = map[string]int{"scsi": 0, "virtio": 1, "sata": 2, "ide": 3, "efidisk": 4, "tpmstate": 5}
	lxcDiskRank  = map[string]int{"rootfs": 0, "mp": 1}
)

func isQemuDiskKey(k string) bool { return qemuDiskKeyPattern.MatchString(k) }
func isLXCDiskKey(k string) bool  { return lxcDiskKeyPattern.MatchString(k) }

// qemuNetModels lists the NIC models accepted by qemu-server; in a config the
// model is written as the key of the MAC ("virtio=BC:24:11:..").
var qemuNetModels = map[string]bool{
	"e1000": true, "e1000-82540em": true, "e1000-82544gc": true, "e1000-82545em": true,
	"e1000e": true, "i82551": true, "i82557b": true, "i82559er": true, "ne2k_isa": true,
	"ne2k_pci": true, "pcnet": true, "rtl8139": true, "virtio": true, "vmxnet3": true,
}

// qemuNetOptions are the non-model keys of a qemu netN value.
var qemuNetOptions = map[string]bool{
	"bridge": true, "firewall": true, "link_down": true, "macaddr": true, "model": true,
	"mtu": true, "queues": true, "rate": true, "tag": true, "trunks": true,
}

// parseNets collects every netN entry, ordered by index.
func parseNets(cfg map[string]string, parse func(key, value string) NetDevice) []NetDevice {
	keys := matchingKeys(cfg, netKeyPattern.MatchString)
	sortConfigKeys(keys, nil)
	out := make([]NetDevice, 0, len(keys))
	for _, k := range keys {
		out = append(out, parse(k, cfg[k]))
	}
	return out
}

// parseQemuNet parses "virtio=BC:24:11:AA:BB:CC,bridge=vmbr0,firewall=1" (or
// the explicit "model=virtio,macaddr=..." form).
func parseQemuNet(key, value string) NetDevice {
	ps := parsePropString(value, "model")
	d := NetDevice{Key: key, Model: ps.value("model"), MAC: normalizeMAC(ps.value("macaddr")), Bridge: ps.value("bridge")}
	for _, kv := range ps {
		if qemuNetOptions[kv.Key] {
			continue
		}
		// "<model>=<mac>": accept unknown future models when the value is a MAC.
		if mac := normalizeMAC(kv.Value); qemuNetModels[kv.Key] || mac != "" {
			if d.Model == "" {
				d.Model = kv.Key
			}
			if d.MAC == "" {
				d.MAC = mac
			}
			break
		}
	}
	return d
}

// parseLXCNet parses "name=eth0,bridge=vmbr0,hwaddr=BC:24:11:..,ip=dhcp,type=veth".
func parseLXCNet(key, value string) NetDevice {
	ps := parsePropString(value, "name")
	model := ps.value("type")
	if model == "" {
		model = "veth"
	}
	return NetDevice{Key: key, Model: model, MAC: normalizeMAC(ps.value("hwaddr")), Bridge: ps.value("bridge")}
}

// parseDisks collects the disks whose key matches, ordered by family then index.
func parseDisks(cfg map[string]string, match func(string) bool, rank map[string]int,
	parse func(key, value string) (DiskDevice, bool)) []DiskDevice {
	keys := matchingKeys(cfg, match)
	sortConfigKeys(keys, rank)
	out := make([]DiskDevice, 0, len(keys))
	for _, k := range keys {
		if d, ok := parse(k, cfg[k]); ok {
			out = append(out, d)
		}
	}
	return out
}

// parseQemuDisk parses "local-lvm:vm-100-disk-0,iothread=1,size=32G". CD-ROM
// drives (media=cdrom, including cloud-init drives) and empty drives are skipped.
func parseQemuDisk(key, value string) (DiskDevice, bool) {
	ps := parsePropString(value, "file")
	vol := ps.value("file")
	if vol == "" || vol == "none" || vol == "cdrom" || ps.value("media") == "cdrom" {
		return DiskDevice{}, false
	}
	return DiskDevice{Key: key, Volume: vol, Storage: volumeStorage(vol), SizeBytes: parseSizeOrZero(ps.value("size"))}, true
}

// parseLXCDisk parses "local-lvm:vm-200-disk-0,size=8G" or a bind mount
// "/mnt/data,mp=/data".
func parseLXCDisk(key, value string) (DiskDevice, bool) {
	ps := parsePropString(value, "volume")
	vol := ps.value("volume")
	if vol == "" {
		return DiskDevice{}, false
	}
	return DiskDevice{Key: key, Volume: vol, Storage: volumeStorage(vol), SizeBytes: parseSizeOrZero(ps.value("size"))}, true
}

// volumeStorage returns the storage id of a volume id ("<storage>:<name>"), or
// "" for host paths (pass-through devices, bind mounts).
func volumeStorage(vol string) string {
	if strings.HasPrefix(vol, "/") {
		return ""
	}
	id, _, found := strings.Cut(vol, ":")
	if !found || !storageIDPattern.MatchString(id) {
		return ""
	}
	return id
}

func matchingKeys(cfg map[string]string, match func(string) bool) []string {
	var keys []string
	for k := range cfg {
		if match(k) {
			keys = append(keys, k)
		}
	}
	return keys
}
