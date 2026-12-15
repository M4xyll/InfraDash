package discovery

import (
	"context"
	"net/netip"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/pkg/protocol"
)

// usableAddr parses an address in CIDR ("203.0.113.10/24") or plain form,
// with an optional IPv6 zone, and reports whether IPAM may record it:
// loopback, link-local, multicast and unspecified addresses never are.
func usableAddr(s string) (netip.Addr, bool) {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '/'); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexByte(s, '%'); i >= 0 {
		s = s[:i]
	}
	a, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Addr{}, false
	}
	a = a.Unmap()
	if !a.IsValid() || a.IsUnspecified() || a.IsLoopback() || a.IsLinkLocalUnicast() || a.IsMulticast() {
		return netip.Addr{}, false
	}
	return a, true
}

// ipRow is a discovered address in a jsonb_to_recordset batch.
type ipRow struct {
	Address string `json:"address"`
	AssetID string `json:"asset_id"`
	Iface   string `json:"iface"`
	MAC     string `json:"mac"`
}

// ipPlan is the set of addresses to record and the assets whose discovered
// addresses are reconciled (rows of these assets not in Rows are deleted).
type ipPlan struct {
	Rows  []ipRow
	Scope []string
	seen  map[netip.Addr]bool
}

func (p *ipPlan) add(addr, assetID, iface, mac string) {
	a, ok := usableAddr(addr)
	if !ok || p.seen[a] {
		return // an address is unique in IPAM: the first holder wins
	}
	p.seen[a] = true
	p.Rows = append(p.Rows, ipRow{Address: a.String(), AssetID: assetID, Iface: iface, MAC: mac})
}

// planIPs collects host interface addresses (when withHost) and guest
// addresses. A guest is only reconciled when it reports at least one address:
// guest IPs come from the QEMU guest agent / LXC interfaces on a best-effort
// basis, so an empty list (agent timeout, stopped VM) is "unknown", and
// releasing the VM's addresses would let IPAM hand them out again.
func planIPs(rep *reportingAsset, inv *protocol.Inventory, withHost bool, guestIDs map[string]string) ipPlan {
	p := ipPlan{Rows: []ipRow{}, Scope: []string{}, seen: map[netip.Addr]bool{}}
	if withHost {
		p.Scope = append(p.Scope, rep.ID)
		for _, in := range inv.Interfaces {
			name, mac := clean(in.Name, maxShortLen), strings.ToLower(clean(in.MAC, 64))
			for _, a := range in.Addresses {
				p.add(a, rep.ID, name, mac)
			}
		}
	}
	for _, g := range reportedGuests(inv.Guests) {
		id, ok := guestIDs[g.ExternalRef]
		if !ok || len(g.IPAddresses) == 0 {
			continue
		}
		p.Scope = append(p.Scope, id)
		mac := ""
		if len(g.MACAddresses) == 1 { // with several NICs the address/NIC pairing is unknown
			mac = strings.ToLower(clean(g.MACAddresses[0], 64))
		}
		for _, a := range g.IPAddresses {
			p.add(a, id, "", mac)
		}
	}
	return p
}

// reconcileIPs records the planned addresses that fall inside a known subnet
// (most specific one) and deletes the discovered addresses of the scoped
// assets that are no longer reported. Rows with source='manual' are never
// modified; addresses outside every subnet are ignored, which keeps Docker
// bridges and other private noise out of IPAM.
//
// An address held by another asset's discovered row only moves when the
// reporter is entitled to it (see movableHolderSQL); otherwise the holder
// keeps it until its own reporter drops it.
func reconcileIPs(ctx context.Context, tx pgx.Tx, rep *reportingAsset, bind binding, plan ipPlan) error {
	if len(plan.Scope) == 0 {
		return nil
	}
	// The most-specific-subnet link is computed under the IPAM link lock
	// (agent-protocol.md §6 step 6): a subnet created or deleted meanwhile
	// would otherwise mislink rows, or fail the whole inventory on the
	// foreign key of a subnet being deleted.
	if err := db.LockIPAMLinksShared(ctx, tx); err != nil {
		return err
	}
	payload, err := jsonParam(plan.Rows)
	if err != nil {
		return err
	}
	if len(plan.Rows) > 0 {
		// interface_name / mac keep their current value when the reporter does
		// not know them (guest addresses) and the holder is unchanged, so the
		// node and an in-guest agent do not overwrite each other.
		_, err = tx.Exec(ctx, `
			INSERT INTO ip_addresses AS ip (address, status, asset_id, interface_name, mac, subnet_id, source)
			SELECT x.address::inet, 'assigned', x.asset_id, x.iface, x.mac, s.id, 'agent'
			FROM jsonb_to_recordset($1::jsonb) AS x(address text, asset_id uuid, iface text, mac text)
			CROSS JOIN LATERAL (
				SELECT sn.id FROM ip_subnets sn WHERE sn.cidr >>= x.address::inet
				ORDER BY masklen(sn.cidr) DESC LIMIT 1
			) s
			ORDER BY x.address::inet
			ON CONFLICT (address) DO UPDATE SET
				status = 'assigned',
				asset_id = EXCLUDED.asset_id,
				interface_name = CASE WHEN EXCLUDED.interface_name <> '' OR ip.asset_id IS DISTINCT FROM EXCLUDED.asset_id
				                      THEN EXCLUDED.interface_name ELSE ip.interface_name END,
				mac = CASE WHEN EXCLUDED.mac <> '' OR ip.asset_id IS DISTINCT FROM EXCLUDED.asset_id
				           THEN EXCLUDED.mac ELSE ip.mac END,
				is_primary = CASE WHEN ip.asset_id IS NOT DISTINCT FROM EXCLUDED.asset_id THEN ip.is_primary ELSE false END,
				subnet_id = EXCLUDED.subnet_id,
				source = 'agent',
				updated_at = now()
			WHERE ip.source <> 'manual'
			  AND (ip.asset_id IS NULL OR ip.asset_id = EXCLUDED.asset_id OR `+movableHolderSQL+`)
			  AND (
				ip.status <> 'assigned' OR ip.source <> 'agent'
				OR ip.asset_id IS DISTINCT FROM EXCLUDED.asset_id
				OR ip.subnet_id IS DISTINCT FROM EXCLUDED.subnet_id
				OR (EXCLUDED.interface_name <> '' AND ip.interface_name <> EXCLUDED.interface_name)
				OR (EXCLUDED.mac <> '' AND ip.mac <> EXCLUDED.mac))`, payload, rep.ID, bind.refPrefix())
		if err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `
		DELETE FROM ip_addresses ip
		WHERE ip.asset_id = ANY($1::uuid[]) AND ip.source <> 'manual'
		  AND NOT EXISTS (
			SELECT 1 FROM jsonb_to_recordset($2::jsonb) AS k(address text, asset_id uuid)
			WHERE k.asset_id = ip.asset_id AND k.address::inet = ip.address)`, plan.Scope, payload)
	return err
}

// movableHolderSQL ($2 = reporting asset id, $3 = bound cluster reference
// prefix, empty when unbound) tells whether the asset holding an address row
// may lose it to the reporter: the reporter itself or one of its guests;
// an asset of the reporter's Proxmox cluster (a guest that migrated or was
// re-addressed, the node of a sibling); or a holder nobody reports for any
// more (no online agent, and not a discovered guest still present on its
// node). A host must not be able to steal the addresses of attended assets
// by listing them on its interfaces.
var movableHolderSQL = `EXISTS (
	SELECT 1 FROM assets h
	WHERE h.id = ip.asset_id AND (
		h.id = $2::uuid OR h.parent_id = $2::uuid
		OR ($3::text <> '' AND starts_with(COALESCE(h.external_ref, ''), $3::text))
		OR NOT (
			(h.source = 'proxmox' AND h.kind = 'vm' AND h.discovered_state <> 'missing')
			OR EXISTS (SELECT 1 FROM agents ag WHERE ag.asset_id = h.id AND ` + db.AgentOnlineSQL("ag") + `))))`
