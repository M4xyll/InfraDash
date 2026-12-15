package discovery_test

import (
	"testing"

	"github.com/infradash/infradash/internal/server/discovery"
	"github.com/infradash/infradash/pkg/protocol"
)

// guestNICs reads the interfaces of an asset as "name=mac up" strings.
func (e *env) guestNICs(assetID string) map[string]string {
	e.t.Helper()
	rows, err := e.pool.Query(e.ctx, `SELECT name, mac, is_up, is_virtual FROM asset_interfaces WHERE asset_id = $1`, assetID)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var name, mac string
		var up, virtual bool
		if err := rows.Scan(&name, &mac, &up, &virtual); err != nil {
			e.t.Fatal(err)
		}
		state := "down"
		if up {
			state = "up"
		}
		if !virtual {
			state += ",physical"
		}
		out[name] = mac + " " + state
	}
	return out
}

func TestGuestNICsRecordedForAgentlessVMs(t *testing.T) {
	e := newEnv(t)
	node := e.server("pve1", "agent", nil)

	web := qemu(101, "web", "running")
	web.NICs = []protocol.GuestNIC{{Name: "net0", MAC: "BC:24:11:00:01:01", Bridge: "vmbr0"}, {Name: "net2", MAC: "bc:24:11:00:01:02"}}
	old := qemu(102, "legacy", "stopped") // older agent: MACs only
	inv := nodeInventory("pve1")
	inv.Guests = []protocol.Guest{web, old}
	e.apply(node, inv, discovery.ApplyOptions{})

	webID, oldID := e.byRef(guestRef("qemu", 101)).ID, e.byRef(guestRef("qemu", 102)).ID
	if got := e.guestNICs(webID); len(got) != 2 || got["net0"] != "bc:24:11:00:01:01 up" || got["net2"] != "bc:24:11:00:01:02 up" {
		t.Fatalf("web interfaces = %v", got)
	}
	if got := e.guestNICs(oldID); len(got) != 1 || got["nic0"] != "bc:24:11:00:00:66 down" {
		t.Fatalf("legacy interfaces = %v", got)
	}

	// A NIC removed from the config disappears; an unread config (no NIC)
	// keeps the last known cards.
	web.NICs = web.NICs[:1]
	old.MACAddresses = nil
	inv.Guests = []protocol.Guest{web, old}
	e.apply(node, inv, discovery.ApplyOptions{})
	if got := e.guestNICs(webID); len(got) != 1 || got["net0"] == "" {
		t.Fatalf("web interfaces after removal = %v", got)
	}
	if got := e.guestNICs(oldID); len(got) != 1 {
		t.Fatalf("legacy interfaces after an unread config = %v", got)
	}

	// Once an in-guest agent reports, its own interface list is
	// authoritative: the node's view no longer touches it.
	e.exec(`INSERT INTO agents (asset_id, token_prefix, token_hash, last_seen_at) VALUES ($1, 'ida_x', '\x02', now())`, webID)
	e.exec(`DELETE FROM asset_interfaces WHERE asset_id = $1`, webID)
	e.exec(`INSERT INTO asset_interfaces (asset_id, name, mac, is_up) VALUES ($1, 'eth0', 'bc:24:11:00:01:01', true)`, webID)
	e.apply(node, inv, discovery.ApplyOptions{})
	if got := e.guestNICs(webID); len(got) != 1 || got["eth0"] != "bc:24:11:00:01:01 up,physical" {
		t.Fatalf("agent-owned interfaces were rewritten: %v", got)
	}
}
