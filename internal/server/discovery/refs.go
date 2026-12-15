package discovery

import "strings"

// Kinds of Proxmox references (docs/agent-protocol.md §5).
const (
	refNode    = "node"
	refStorage = "storage"
	refDisk    = "disk"
	refShared  = "shared"
)

// pveRef is a parsed Proxmox reference "pve:<cluster>:<kind>:<parts...>".
type pveRef struct {
	Cluster string
	Kind    string
	Parts   []string
}

// parsePVERef splits a Proxmox reference. Cluster ids, node and storage
// names never contain ':' (the protocol helpers sanitise them), so a
// reference with extra separators is malformed — except disk references,
// whose volume id ("local-lvm:vm-101-disk-0") legitimately contains one.
func parsePVERef(ref string) (pveRef, bool) {
	rest, ok := strings.CutPrefix(ref, "pve:")
	if !ok {
		return pveRef{}, false
	}
	parts := strings.Split(rest, ":")
	if len(parts) < 3 || parts[0] == "" || parts[1] == "" {
		return pveRef{}, false
	}
	for _, p := range parts[2:] {
		if p == "" {
			return pveRef{}, false
		}
	}
	r := pveRef{Cluster: parts[0], Kind: parts[1], Parts: parts[2:]}
	switch r.Kind {
	case refNode:
		ok = len(r.Parts) == 1
	case guestQemu, guestLXC:
		ok = len(r.Parts) == 1 && isDigits(r.Parts[0])
	case refStorage:
		ok = len(r.Parts) == 2
	case refDisk:
		ok = true
	default:
		ok = false
	}
	return r, ok
}

func isDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

// parseNodeRef returns the cluster and node of a node reference.
func parseNodeRef(ref string) (cluster, node string, ok bool) {
	r, ok := parsePVERef(ref)
	if !ok || r.Kind != refNode {
		return "", "", false
	}
	return r.Cluster, r.Parts[0], true
}
