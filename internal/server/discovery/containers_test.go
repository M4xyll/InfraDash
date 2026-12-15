package discovery

import (
	"testing"

	"github.com/infradash/infradash/pkg/protocol"
)

func TestReportedContainers(t *testing.T) {
	got := reportedContainers([]protocol.Container{
		{ExternalRef: "docker:bbb"}, {ExternalRef: "docker:aaa"}, {ExternalRef: "docker:aaa"},
		{ExternalRef: "docker:"}, {ExternalRef: "pve:c:qemu:1"}, {ExternalRef: ""},
	})
	if len(got) != 2 || got[0].ExternalRef != "docker:aaa" || got[1].ExternalRef != "docker:bbb" {
		t.Fatalf("unexpected containers: %+v", got)
	}
}

func TestContainerName(t *testing.T) {
	cases := []struct {
		c    protocol.Container
		want string
	}{
		{protocol.Container{Name: "/nginx", ID: "0123456789abcdef"}, "nginx"},
		{protocol.Container{Name: "", ID: "0123456789abcdef"}, "0123456789ab"},
		{protocol.Container{ExternalRef: "docker:fedcba9876543210"}, "fedcba987654"},
	}
	for _, c := range cases {
		if got := containerName(c.c); got != c.want {
			t.Errorf("containerName(%+v) = %q, want %q", c.c, got, c.want)
		}
	}
}

func TestMergeContainer(t *testing.T) {
	a, b := "vm-a", "vm-b"
	cur := childAsset{Kind: "container", Source: "agent", ParentID: &a, Name: "old", Image: "nginx:1.25", State: "running"}
	want := childAsset{ParentID: &b, Name: "new", Image: "nginx:1.27", State: "exited"}
	next := mergeContainer(cur, want)
	if *next.ParentID != "vm-b" || next.Name != "new" || next.Image != "nginx:1.27" || next.State != "exited" {
		t.Fatalf("agent container merge: %+v", next)
	}
	cur.Source = "manual"
	if next = mergeContainer(cur, want); next.Name != "old" || next.Image != "nginx:1.25" || next.State != "exited" {
		t.Fatalf("manual container merge: %+v", next)
	}
	if next.sameRuntime(cur) {
		t.Fatal("state change not detected")
	}
}
