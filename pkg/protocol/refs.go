package protocol

import (
	"fmt"
	"strings"
)

// External reference helpers. External references uniquely identify discovered
// objects across agents and the agentless Proxmox integration so the same VM is
// never imported twice. Formats (docs/agent-protocol.md §5):
//
//	pve:<cluster_id>:node:<node>
//	pve:<cluster_id>:qemu:<vmid>
//	pve:<cluster_id>:lxc:<vmid>
//	pve:<cluster_id>:storage:<node>:<storage>   (local storage)
//	pve:<cluster_id>:storage:shared:<storage>   (shared storage)
//	pve:<cluster_id>:disk:<volid>
//	docker:<container id>                        (namespaced by the server)
//	zfs:<pool>                                   (namespaced by the server)

// ProxmoxClusterID returns the cluster identifier used in references: the cluster
// name when the node is clustered, otherwise "standalone-<node>".
func ProxmoxClusterID(clusterName, node string) string {
	if clusterName != "" {
		return sanitizeRefPart(clusterName)
	}
	return "standalone-" + sanitizeRefPart(node)
}

func ProxmoxNodeRef(clusterID, node string) string {
	return fmt.Sprintf("pve:%s:node:%s", clusterID, sanitizeRefPart(node))
}

// ProxmoxGuestRef builds the reference of a VM ("qemu") or container ("lxc").
func ProxmoxGuestRef(clusterID, guestType string, vmid int) string {
	return fmt.Sprintf("pve:%s:%s:%d", clusterID, guestType, vmid)
}

// ProxmoxStorageRef builds a storage reference. Shared storages use "shared" in
// place of the node name so every node reports the same reference.
func ProxmoxStorageRef(clusterID, node, storage string, shared bool) string {
	scope := sanitizeRefPart(node)
	if shared {
		scope = "shared"
	}
	return fmt.Sprintf("pve:%s:storage:%s:%s", clusterID, scope, sanitizeRefPart(storage))
}

func ProxmoxDiskRef(clusterID, volid string) string {
	return fmt.Sprintf("pve:%s:disk:%s", clusterID, volid)
}

func DockerContainerRef(containerID string) string {
	return "docker:" + strings.ToLower(containerID)
}

func ZFSPoolRef(pool string) string {
	return "zfs:" + sanitizeRefPart(pool)
}

// IsGloballyUniqueRef reports whether a reference is unique across all hosts
// (pve:). Other references (docker:, zfs:) must be namespaced by the server
// with the reporting asset id: "agent:<asset_id>:<ref>". Docker ids are only
// unique per daemon (cloned VM images share them) and a container never moves
// between hosts, so a host must not be able to claim another host's container
// by reporting its id.
func IsGloballyUniqueRef(ref string) bool {
	return strings.HasPrefix(ref, "pve:")
}

// NamespacedRef namespaces a host-local reference with the reporting asset id.
func NamespacedRef(assetID, ref string) string {
	if IsGloballyUniqueRef(ref) {
		return ref
	}
	return "agent:" + assetID + ":" + ref
}

func sanitizeRefPart(s string) string {
	s = strings.TrimSpace(s)
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			return r
		default:
			return '_'
		}
	}, s)
}
