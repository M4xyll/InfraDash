package discovery

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/pkg/protocol"
)

// Proxmox guest types and the asset subtypes they map to.
const (
	guestQemu = "qemu"
	guestLXC  = "lxc"
)

// guestSubtype maps a Proxmox guest type to assets.subtype.
func guestSubtype(guestType string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(guestType)) {
	case guestQemu:
		return "vm", true
	case guestLXC:
		return "lxc", true
	}
	return "", false
}

// validGuestRef accepts only well-formed Proxmox guest references of the
// given type: an agent must not be able to claim arbitrary assets (docker
// refs, node refs...) as its guests.
func validGuestRef(ref, guestType string) bool {
	r, ok := parsePVERef(ref)
	return ok && r.Kind == strings.ToLower(strings.TrimSpace(guestType))
}

// reportedGuests returns the non-template guests with a valid reference and
// type, deduplicated and sorted by reference (the lock order).
func reportedGuests(list []protocol.Guest) []protocol.Guest {
	out := make([]protocol.Guest, 0, len(list))
	seen := map[string]bool{}
	for _, g := range list {
		g.ExternalRef = clean(g.ExternalRef, maxShortLen)
		if g.Template || seen[g.ExternalRef] {
			continue
		}
		if _, ok := guestSubtype(g.Type); !ok || !validGuestRef(g.ExternalRef, g.Type) {
			continue
		}
		seen[g.ExternalRef] = true
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ExternalRef < out[j].ExternalRef })
	return out
}

// desiredGuest builds the asset a reported guest should be stored as.
func desiredGuest(rep *reportingAsset, g protocol.Guest) childAsset {
	subtype, _ := guestSubtype(g.Type)
	name := clean(g.Name, maxNameLen)
	if name == "" {
		name = defaultGuestName(subtype, g.VMID)
	}
	parent := rep.ID
	return childAsset{
		Ref: g.ExternalRef, Kind: "vm", Subtype: subtype, Source: SourceProxmox,
		ParentID: &parent, LocationID: rep.LocationID, Name: name,
		OS: guestOS(g.Type, g.OSType), CPUCores: optInt(g.CPUs),
		MemoryBytes: optI64(g.MemoryMax), DiskBytes: optI64(g.DiskMax),
		State: clean(g.State, maxStateLen),
	}
}

func defaultGuestName(subtype string, vmid int) string {
	if subtype == "lxc" {
		return fmt.Sprintf("CT %d", vmid)
	}
	return fmt.Sprintf("VM %d", vmid)
}

// mergeGuest applies §6 step 3 to an existing guest: it follows the reporting
// node (migration), takes the runtime state, and refreshes hardware facts
// unless the asset is manual or runs its own agent (whose in-guest view would
// otherwise flap against the hypervisor's view every inventory). The name
// and user fields are never touched; the OS only fills an empty value.
func mergeGuest(cur, want childAsset) childAsset {
	next := cur
	next.ParentID = want.ParentID
	if want.State != "" {
		next.State = want.State
	}
	overwrite := cur.Source != sourceManual && !cur.HasAgent
	next.CPUCores = mergePtr(cur.CPUCores, want.CPUCores, overwrite)
	next.MemoryBytes = mergePtr(cur.MemoryBytes, want.MemoryBytes, overwrite)
	next.DiskBytes = mergePtr(cur.DiskBytes, want.DiskBytes, overwrite)
	next.OS = mergeStr(cur.OS, want.OS, false)
	return next
}

// reconcileGuests upserts the reported guests of the reporter's cluster
// under the reporting asset — taking them from another node of the cluster
// when they migrated — and starts the absence grace period of the ones that
// disappeared (never deleted: a VM may be temporarily invisible, and
// deleting it would drop its history and user data).
func (r *Reconciler) reconcileGuests(ctx context.Context, tx pgx.Tx, rep *reportingAsset, guests []protocol.Guest, cs *changeSet) error {
	refs := make([]string, len(guests))
	for i, g := range guests {
		refs[i] = g.ExternalRef
	}
	if dead, err := tombstonedRefs(ctx, tx, refs); err != nil {
		return err
	} else if len(dead) > 0 {
		// Guests the user deleted from the inventory UI stay deleted.
		kept := make([]protocol.Guest, 0, len(guests))
		for _, g := range guests {
			if !dead[g.ExternalRef] {
				kept = append(kept, g)
			}
		}
		guests = kept
	}
	current, err := loadChildren(ctx, tx, refs)
	if err != nil {
		return err
	}
	ancestors, err := ancestorIDs(ctx, tx, rep)
	if err != nil {
		return err
	}
	desired := make([]childAsset, 0, len(guests))
	present := make([]string, 0, len(guests))
	for _, g := range guests {
		if cur, ok := current[g.ExternalRef]; ok && (cur.Kind != "vm" || cur.ID == rep.ID || ancestors[cur.ID]) {
			r.log.Warn("discovery: guest reference held by an incompatible asset, skipped",
				"asset_id", rep.ID, "external_ref", g.ExternalRef, "holder_id", cur.ID)
			continue
		}
		desired = append(desired, desiredGuest(rep, g))
		present = append(present, g.ExternalRef)
	}
	ids, err := upsertChildren(ctx, tx, desired, current, mergeGuest, cs)
	if err != nil {
		return err
	}
	if err := clearAbsence(ctx, tx, ids); err != nil {
		return err
	}
	nics, scope := planGuestNICs(guests, ids, current)
	if err := replaceGuestNICs(ctx, tx, nics, scope); err != nil {
		return fmt.Errorf("guest interfaces: %w", err)
	}
	return markAbsentGuests(ctx, tx, rep.ID, present, cs)
}

// guestIDsUnder maps the given guest references to the ids of the vm assets
// currently placed under parentID (the guests this reporter is authoritative
// for: allocations and guest IPs are only written for them).
func guestIDsUnder(ctx context.Context, tx pgx.Tx, parentID string, refs []string) (map[string]string, error) {
	out := make(map[string]string, len(refs))
	if len(refs) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT id, external_ref FROM assets
		WHERE parent_id = $1 AND kind = 'vm' AND external_ref = ANY($2::text[])`, parentID, refs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, ref string
		if err := rows.Scan(&id, &ref); err != nil {
			return nil, err
		}
		out[ref] = id
	}
	return out, rows.Err()
}

// guestOSNames humanises Proxmox ostype values (qemu and lxc).
var guestOSNames = map[string]string{
	"l26": "Linux", "l24": "Linux 2.4", "solaris": "Solaris",
	"win11": "Windows 11", "win10": "Windows 10", "win8": "Windows 8", "win7": "Windows 7",
	"wvista": "Windows Vista", "wxp": "Windows XP", "w2k": "Windows 2000",
	"w2k3": "Windows Server 2003", "w2k8": "Windows Server 2008",
	"debian": "Debian", "ubuntu": "Ubuntu", "centos": "CentOS", "fedora": "Fedora",
	"opensuse": "openSUSE", "archlinux": "Arch Linux", "alpine": "Alpine Linux",
	"gentoo": "Gentoo", "nixos": "NixOS", "devuan": "Devuan",
}

// guestOS converts a Proxmox ostype into the asset os field ("" when
// unknown, so the field stays fillable by an in-guest agent).
func guestOS(guestType, osType string) string {
	t := strings.ToLower(clean(osType, 64))
	switch t {
	case "", "other", "unmanaged":
		return ""
	}
	if name, ok := guestOSNames[t]; ok {
		return name
	}
	return t
}
