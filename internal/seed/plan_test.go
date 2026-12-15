package seed

import (
	"reflect"
	"strings"
	"testing"
)

func mustBuild(t *testing.T, seed uint64, size Size) *Plan {
	t.Helper()
	p, err := Build(seed, size)
	if err != nil {
		t.Fatalf("Build(%d, %s): %v", seed, size, err)
	}
	return p
}

func TestBuildIsDeterministic(t *testing.T) {
	for _, size := range []Size{SizeSmall, SizeMedium, SizeLarge} {
		a, b := mustBuild(t, 42, size), mustBuild(t, 42, size)
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("size %s: two builds with the same seed differ", size)
		}
	}
}

func TestBuildDependsOnSeed(t *testing.T) {
	a, b := mustBuild(t, 1, SizeMedium), mustBuild(t, 2, SizeMedium)
	if a.Servers[0].MachineID == b.Servers[0].MachineID || a.Containers[0].ID == b.Containers[0].ID {
		t.Fatal("different seeds produced the same identifiers")
	}
	// The catalog part is stable: names and addresses do not depend on the seed.
	if a.VMs[0].Name != b.VMs[0].Name || a.Servers[0].Name != b.Servers[0].Name {
		t.Fatal("catalog names changed with the seed")
	}
}

func countAddresses(p *Plan, statuses ...string) int {
	n := 0
	for _, a := range p.Addresses {
		for _, s := range statuses {
			if a.Status == s {
				n++
			}
		}
	}
	return n
}

// TestMediumMatchesTheBrief pins the reference dataset (docs/demo.md).
func TestMediumMatchesTheBrief(t *testing.T) {
	p := mustBuild(t, 42, SizeMedium)
	checks := []struct {
		what     string
		got      int
		min, max int
	}{
		{"locations", len(p.Locations), 3, 3},
		{"servers", len(p.Servers), 12, 12},
		{"vms", len(p.VMs), 42, 48},
		{"containers", len(p.Containers), 55, 65},
		{"monitors", len(p.Monitors), 23, 27},
		{"assigned+reserved ips", countAddresses(p, "assigned", "reserved"), 135, 170},
		{"backup targets", len(p.Targets), 3, 3},
		{"backup jobs", len(p.Jobs), 18, 24},
		{"attacks", len(p.Attacks), 21, 21},
	}
	for _, c := range checks {
		if c.got < c.min || c.got > c.max {
			t.Errorf("%s = %d, want %d..%d", c.what, c.got, c.min, c.max)
		}
	}
	active := 0
	for _, a := range p.Attacks {
		if a.Active {
			active++
		}
	}
	if active != 1 {
		t.Errorf("active attacks = %d, want 1", active)
	}
	subtypes := map[string]int{}
	for _, v := range p.VMs {
		subtypes[v.Subtype]++
	}
	for _, st := range []string{"vm", "lxc", "vps", "vds"} {
		if subtypes[st] == 0 {
			t.Errorf("no VM of subtype %s", st)
		}
	}
	types := map[string]bool{}
	for _, pl := range p.Pools {
		types[pl.Type] = true
	}
	for _, typ := range []string{"lvm-thin", "zfs", "ceph", "nfs", "dir", "lvm"} {
		if !types[typ] {
			t.Errorf("no pool of type %s", typ)
		}
	}
}

func TestSizesAreOrdered(t *testing.T) {
	s, m, l := mustBuild(t, 7, SizeSmall), mustBuild(t, 7, SizeMedium), mustBuild(t, 7, SizeLarge)
	if !(len(s.VMs) < len(m.VMs) && len(m.VMs) < len(l.VMs)) {
		t.Errorf("vms: small %d, medium %d, large %d", len(s.VMs), len(m.VMs), len(l.VMs))
	}
	if !(len(s.Servers) < len(m.Servers) && len(m.Servers) < len(l.Servers)) {
		t.Errorf("servers: small %d, medium %d, large %d", len(s.Servers), len(m.Servers), len(l.Servers))
	}
	if len(l.Containers) < 150 {
		t.Errorf("large containers = %d, want ≥ 150", len(l.Containers))
	}
}

func TestDiscoveredGuestsAreCoherent(t *testing.T) {
	p := mustBuild(t, 42, SizeMedium)
	for _, v := range p.VMs {
		if !v.Discovered {
			if v.Ref != "" || len(v.Disks) != 0 {
				t.Errorf("manual vm %s has Proxmox data", v.Name)
			}
			continue
		}
		if !strings.HasPrefix(v.Ref, "pve:") || !strings.Contains(v.Ref, ":"+v.GuestType+":") {
			t.Errorf("vm %s: bad reference %q", v.Name, v.Ref)
		}
		if len(v.Disks) == 0 {
			t.Errorf("vm %s has no disk", v.Name)
		}
		if v.Running() && len(v.IPs) == 0 {
			t.Errorf("running vm %s reports no address", v.Name)
		}
		if !v.Running() && len(v.IPs) != 0 {
			t.Errorf("stopped vm %s reports addresses", v.Name)
		}
	}
}

func TestMonitorsTargetTheDemoHostOnly(t *testing.T) {
	p := mustBuild(t, 42, SizeMedium)
	for _, m := range p.Monitors {
		host := m.Target
		if m.Type == "http" {
			host = strings.SplitN(strings.SplitN(m.Target, "://", 2)[1], ":", 2)[0]
		}
		loopback := strings.HasPrefix(host, "127.")
		documentation := strings.HasPrefix(host, "192.0.2.") || strings.HasPrefix(host, "198.51.100.") || strings.HasPrefix(host, "203.0.113.")
		if !loopback && !documentation {
			t.Errorf("monitor %s targets %s outside loopback and documentation ranges", m.Name, host)
		}
		if m.Sim != SimNone && !strings.HasPrefix(m.SimAddr, host+":") {
			t.Errorf("monitor %s: simulator %s does not serve %s", m.Name, m.SimAddr, host)
		}
	}
}

func TestPlansValidate(t *testing.T) {
	for _, seed := range []uint64{0, 1, 42, 1 << 40} {
		for _, size := range []Size{SizeSmall, SizeMedium, SizeLarge} {
			if err := Validate(mustBuild(t, seed, size)); err != nil {
				t.Errorf("seed %d size %s: %v", seed, size, err)
			}
		}
	}
}

func TestValidateRejectsIncoherentPlans(t *testing.T) {
	p := mustBuild(t, 42, SizeSmall)
	p.Addresses = append(p.Addresses, Address{IP: p.Addresses[0].IP, Subnet: p.Addresses[0].Subnet, Status: "reserved"})
	p.Pools[0].Used = p.Pools[0].Total + 1
	p.Containers[0].Host = "vm:nope"
	err := Validate(p)
	for _, want := range []string{"duplicate", "used", "does not run Docker"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Validate error %v, want it to mention %q", err, want)
		}
	}
}
