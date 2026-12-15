package discovery

import "testing"

func TestParsePVERef(t *testing.T) {
	valid := map[string]pveRef{
		"pve:lab:node:pve1":                    {Cluster: "lab", Kind: refNode, Parts: []string{"pve1"}},
		"pve:lab:qemu:101":                     {Cluster: "lab", Kind: guestQemu, Parts: []string{"101"}},
		"pve:standalone-x:lxc:7":               {Cluster: "standalone-x", Kind: guestLXC, Parts: []string{"7"}},
		"pve:lab:storage:shared:ceph":          {Cluster: "lab", Kind: refStorage, Parts: []string{"shared", "ceph"}},
		"pve:lab:disk:local-lvm:vm-1-disk-0":   {Cluster: "lab", Kind: refDisk, Parts: []string{"local-lvm", "vm-1-disk-0"}},
		"pve:lab:disk:local:101/vm-101-disk-0": {Cluster: "lab", Kind: refDisk, Parts: []string{"local", "101/vm-101-disk-0"}},
	}
	for ref, want := range valid {
		got, ok := parsePVERef(ref)
		if !ok || got.Cluster != want.Cluster || got.Kind != want.Kind || len(got.Parts) != len(want.Parts) {
			t.Errorf("parsePVERef(%q) = %+v %v, want %+v", ref, got, ok, want)
		}
	}
	invalid := []string{
		"", "pve:", "pve:lab", "pve:lab:node:", "pve::node:x", "docker:abc", "zfs:tank",
		"pve:lab:qemu:1:node:x", // forged cluster id carrying separators
		"pve:lab:qemu:abc", "pve:lab:lxc:", "pve:lab:storage:pve1", "pve:lab:storage:pve1:x:y",
		"pve:lab:storage::x", "pve:lab:vm:1", "agent:id:zfs:tank",
	}
	for _, ref := range invalid {
		if r, ok := parsePVERef(ref); ok {
			t.Errorf("parsePVERef(%q) accepted: %+v", ref, r)
		}
	}
}

func TestBindingAccepts(t *testing.T) {
	b := binding{Cluster: "lab", Node: "pve1"}
	guests := map[string]bool{
		"pve:lab:qemu:101":   true,
		"pve:lab:lxc:102":    true,
		"pve:other:qemu:101": false, // another cluster
		"pve:lab:node:pve2":  false,
		"docker:abc":         false,
		"pve:lab:qemu:x":     false,
	}
	for ref, want := range guests {
		if got := b.acceptsGuest(ref); got != want {
			t.Errorf("acceptsGuest(%q) = %v", ref, got)
		}
		if (binding{}).acceptsGuest(ref) {
			t.Errorf("unbound reporter accepted guest %q", ref)
		}
	}
	pools := map[string]bool{
		"pve:lab:storage:pve1:local-lvm": true,
		"pve:lab:storage:shared:ceph":    true,
		"pve:lab:storage:pve2:local-lvm": false, // another node's local storage
		"pve:other:storage:shared:ceph":  false,
		"pve:lab:qemu:101":               false,
		"zfs:tank":                       true, // host-local: namespaced, always its own
	}
	for ref, want := range pools {
		if got := b.acceptsPool(ref); got != want {
			t.Errorf("acceptsPool(%q) = %v", ref, got)
		}
	}
	if (binding{}).acceptsPool("pve:lab:storage:shared:ceph") || !(binding{}).acceptsPool("zfs:tank") {
		t.Error("unbound reporter: only host-local pools")
	}
	if !b.acceptsDisk("pve:lab:disk:ceph:vm-1-disk-0") || b.acceptsDisk("pve:other:disk:ceph:vm-1-disk-0") ||
		!b.acceptsDisk("disk:raw") || b.acceptsDisk("pve:lab:storage:shared:ceph") {
		t.Error("acceptsDisk")
	}
	if b.refPrefix() != "pve:lab:" || (binding{}).refPrefix() != "" {
		t.Error("refPrefix")
	}
}

func TestReporterBinding(t *testing.T) {
	ref := "pve:lab:node:pve1"
	guestRef := "pve:lab:qemu:101"
	agent, integration := ApplyOptions{Reporter: SourceAgent}, ApplyOptions{Reporter: SourceProxmox}
	server := &reportingAsset{Kind: "server", Facts: hostFacts{ExternalRef: &ref}}
	cases := []struct {
		name     string
		rep      *reportingAsset
		reported string
		opts     ApplyOptions
		want     binding
	}{
		{"agent reporting its bound identity", server, ref, agent, binding{Cluster: "lab", Node: "pve1"}},
		{"agent reporting another identity", server, "pve:other:node:pve1", agent, binding{}},
		{"agent without identity", server, "", agent, binding{}},
		{"agent with Proxmox collection disabled", server, ref, ApplyOptions{Reporter: SourceAgent, IgnoreProxmox: true}, binding{}},
		{"integration (identity from its API)", server, "", integration, binding{Cluster: "lab", Node: "pve1"}},
		{"unbound server", &reportingAsset{Kind: "server"}, ref, agent, binding{}},
		{"in-guest agent of a VM", &reportingAsset{Kind: "vm", Facts: hostFacts{ExternalRef: &guestRef}}, ref, agent, binding{}},
		{"vm carrying a node ref", &reportingAsset{Kind: "vm", Facts: hostFacts{ExternalRef: &ref}}, ref, agent, binding{}},
		{"server whose ref is a guest ref", &reportingAsset{Kind: "server", Facts: hostFacts{ExternalRef: &guestRef}}, guestRef, agent, binding{}},
	}
	for _, c := range cases {
		if got := reporterBinding(c.rep, c.reported, c.opts); got != c.want {
			t.Errorf("%s: binding = %+v, want %+v", c.name, got, c.want)
		}
	}
}
