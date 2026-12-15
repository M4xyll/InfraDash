package discovery

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/pkg/protocol"
)

// guestNICRow is one hypervisor-side network card of a guest in a
// jsonb_to_recordset batch.
type guestNICRow struct {
	AssetID string `json:"asset_id"`
	Name    string `json:"name"`
	MAC     string `json:"mac"`
	IsUp    bool   `json:"is_up"`
}

// guestNICs returns the configured network cards of a guest, normalised.
// Older agents only send MACAddresses: their cards get neutral names (nicN)
// since the netN key they came from is unknown.
func guestNICs(g protocol.Guest) []protocol.GuestNIC {
	out := []protocol.GuestNIC{}
	seenName, seenMAC := map[string]bool{}, map[string]bool{}
	add := func(name, mac string) {
		name, mac = clean(name, maxShortLen), strings.ToLower(clean(mac, 64))
		if name == "" || mac == "" || seenName[name] || seenMAC[mac] {
			return
		}
		seenName[name], seenMAC[mac] = true, true
		out = append(out, protocol.GuestNIC{Name: name, MAC: mac})
	}
	if len(g.NICs) > 0 {
		for _, n := range g.NICs {
			add(n.Name, n.MAC)
		}
		return out
	}
	for i, mac := range g.MACAddresses {
		add(fmt.Sprintf("nic%d", i), mac)
	}
	return out
}

// planGuestNICs selects the guests whose interfaces the hypervisor view
// defines: stored guests without an active agent (an in-guest agent reports
// its own, richer interface list and must not flap against this one) that
// report at least one card (an empty list means the config was not read).
func planGuestNICs(guests []protocol.Guest, ids map[string]string, current map[string]childAsset) ([]guestNICRow, []string) {
	rows, scope := []guestNICRow{}, []string{}
	for _, g := range guests {
		id, ok := ids[g.ExternalRef]
		if !ok || current[g.ExternalRef].HasAgent {
			continue
		}
		nics := guestNICs(g)
		if len(nics) == 0 {
			continue
		}
		scope = append(scope, id)
		up := strings.EqualFold(strings.TrimSpace(g.State), "running")
		for _, n := range nics {
			rows = append(rows, guestNICRow{AssetID: id, Name: n.Name, MAC: n.MAC, IsUp: up})
		}
	}
	return rows, scope
}

// replaceGuestNICs makes the interfaces of the scoped guests mirror their
// configured cards. They are what the enrollment auto-link matches an
// in-guest agent's MAC addresses against (agent-protocol.md §2), so a VM
// without guest-agent IPs can still be linked by MAC.
func replaceGuestNICs(ctx context.Context, tx pgx.Tx, rows []guestNICRow, scope []string) error {
	if len(scope) == 0 {
		return nil
	}
	payload, err := jsonParam(rows)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO asset_interfaces AS i (asset_id, name, mac, is_up, is_virtual, updated_at)
		SELECT x.asset_id, x.name, x.mac, x.is_up, true, now()
		FROM jsonb_to_recordset($1::jsonb) AS x(asset_id uuid, name text, mac text, is_up boolean)
		ORDER BY x.asset_id, x.name
		ON CONFLICT (asset_id, name) DO UPDATE SET
			mac = EXCLUDED.mac, is_up = EXCLUDED.is_up, is_virtual = true, addresses = '{}',
			mtu = NULL, speed_mbps = NULL, is_uplink = false, updated_at = now()
		WHERE i.mac <> EXCLUDED.mac OR i.is_up <> EXCLUDED.is_up OR NOT i.is_virtual
		   OR i.addresses <> '{}' OR i.is_uplink`, payload)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		DELETE FROM asset_interfaces i
		WHERE i.asset_id = ANY($1::uuid[])
		  AND NOT EXISTS (
			SELECT 1 FROM jsonb_to_recordset($2::jsonb) AS k(asset_id uuid, name text)
			WHERE k.asset_id = i.asset_id AND k.name = i.name)`, scope, payload)
	return err
}
