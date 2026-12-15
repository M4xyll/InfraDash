package discovery

import (
	"reflect"
	"testing"

	"github.com/infradash/infradash/pkg/protocol"
)

func TestGuestNICs(t *testing.T) {
	g := protocol.Guest{
		MACAddresses: []string{"BC:24:11:00:00:01"},
		NICs: []protocol.GuestNIC{
			{Name: "net1", MAC: "BC:24:11:00:00:02"},
			{Name: "net3", MAC: "bc:24:11:00:00:03"},
			{Name: "net3", MAC: "bc:24:11:00:00:04"}, // duplicate name
			{Name: "net4", MAC: "bc:24:11:00:00:03"}, // duplicate MAC
			{Name: "net5", MAC: ""},
		},
	}
	want := []protocol.GuestNIC{{Name: "net1", MAC: "bc:24:11:00:00:02"}, {Name: "net3", MAC: "bc:24:11:00:00:03"}}
	if got := guestNICs(g); !reflect.DeepEqual(got, want) {
		t.Fatalf("guestNICs with NICs = %+v, want %+v", got, want)
	}

	// Older agents: MACs only, neutral names.
	old := protocol.Guest{MACAddresses: []string{"BC:24:11:00:00:01", "", "bc:24:11:00:00:01", "bc:24:11:00:00:05"}}
	want = []protocol.GuestNIC{{Name: "nic0", MAC: "bc:24:11:00:00:01"}, {Name: "nic3", MAC: "bc:24:11:00:00:05"}}
	if got := guestNICs(old); !reflect.DeepEqual(got, want) {
		t.Fatalf("guestNICs from MACs = %+v, want %+v", got, want)
	}
	if got := guestNICs(protocol.Guest{}); got == nil || len(got) != 0 {
		t.Fatalf("guestNICs(empty) = %#v, want empty non-nil", got)
	}
}

func TestPlanGuestNICs(t *testing.T) {
	guests := []protocol.Guest{
		{ExternalRef: "pve:c:qemu:1", State: "running", MACAddresses: []string{"aa:00:00:00:00:01"}},
		{ExternalRef: "pve:c:qemu:2", State: "stopped", NICs: []protocol.GuestNIC{{Name: "net0", MAC: "aa:00:00:00:00:02"}}},
		{ExternalRef: "pve:c:qemu:3", State: "running", MACAddresses: []string{"aa:00:00:00:00:03"}}, // has an agent
		{ExternalRef: "pve:c:qemu:4", State: "running"},                                              // config unread
		{ExternalRef: "pve:c:qemu:5", State: "running", MACAddresses: []string{"aa:00:00:00:00:05"}}, // not stored
	}
	ids := map[string]string{"pve:c:qemu:1": "id1", "pve:c:qemu:2": "id2", "pve:c:qemu:3": "id3", "pve:c:qemu:4": "id4"}
	current := map[string]childAsset{"pve:c:qemu:3": {HasAgent: true}}
	rows, scope := planGuestNICs(guests, ids, current)
	wantRows := []guestNICRow{
		{AssetID: "id1", Name: "nic0", MAC: "aa:00:00:00:00:01", IsUp: true},
		{AssetID: "id2", Name: "net0", MAC: "aa:00:00:00:00:02", IsUp: false},
	}
	if !reflect.DeepEqual(rows, wantRows) || !reflect.DeepEqual(scope, []string{"id1", "id2"}) {
		t.Fatalf("planGuestNICs = %+v / %v", rows, scope)
	}
}
