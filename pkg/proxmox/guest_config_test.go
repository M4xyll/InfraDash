package proxmox

import (
	"context"
	"reflect"
	"testing"
)

func TestQemuConfigFromFixture(t *testing.T) {
	f := newFakePVE(t, clusteredRoutes())
	cfg, err := f.client(t).QemuConfig(context.Background(), "pve1", 100)
	if err != nil {
		t.Fatalf("QemuConfig: %v", err)
	}
	if cfg.Name != "web-01" || cfg.Cores != 4 || cfg.Sockets != 1 || cfg.CPUs() != 4 {
		t.Errorf("identity/cpu = %+v", cfg)
	}
	if cfg.MemoryBytes != 8192<<20 || cfg.OSType != "l26" || cfg.Template || !cfg.Agent {
		t.Errorf("memory/os/template/agent = %+v", cfg)
	}
	if !reflect.DeepEqual(cfg.Tags, []string{"prod", "web"}) {
		t.Errorf("Tags = %v", cfg.Tags)
	}
	wantNets := []NetDevice{
		{Key: "net0", Model: "virtio", MAC: "bc:24:11:3a:5f:01", Bridge: "vmbr0"},
		{Key: "net1", Model: "e1000", MAC: "bc:24:11:3a:5f:02", Bridge: "vmbr1"},
	}
	if !reflect.DeepEqual(cfg.Nets, wantNets) {
		t.Errorf("Nets = %+v", cfg.Nets)
	}
	// ide0 (empty cdrom), ide2 (iso cdrom) and unused0 are excluded.
	wantDisks := []DiskDevice{
		{Key: "scsi0", Volume: "local-lvm:vm-100-disk-0", Storage: "local-lvm", SizeBytes: 32 << 30},
		{Key: "scsi1", Volume: "ceph-pool:vm-100-disk-1", Storage: "ceph-pool", SizeBytes: 100 << 30},
		{Key: "efidisk0", Volume: "local-lvm:vm-100-disk-2", Storage: "local-lvm", SizeBytes: 4 << 20},
	}
	if !reflect.DeepEqual(cfg.Disks, wantDisks) {
		t.Errorf("Disks = %+v", cfg.Disks)
	}
}

func TestQemuConfigExplicitModelAndPassthrough(t *testing.T) {
	f := newFakePVE(t, clusteredRoutes())
	cfg, err := f.client(t).QemuConfig(context.Background(), "pve1", 101)
	if err != nil {
		t.Fatalf("QemuConfig: %v", err)
	}
	if cfg.MemoryBytes != 4096<<20 || !cfg.Agent || cfg.OSType != "win11" {
		t.Errorf("cfg = %+v", cfg)
	}
	if len(cfg.Nets) != 1 || cfg.Nets[0].Model != "virtio" || cfg.Nets[0].MAC != "bc:24:11:9e:00:65" {
		t.Errorf("Nets = %+v", cfg.Nets)
	}
	wantDisks := []DiskDevice{
		{Key: "sata0", Volume: "local-lvm:vm-101-disk-1", Storage: "local-lvm", SizeBytes: 80 << 30},
		{Key: "sata1", Volume: "/dev/disk/by-id/ata-WDC_WD40EFRX-68N32N0_WD-WCC7K1234567", Storage: "", SizeBytes: 3907018584 << 10},
		{Key: "efidisk0", Volume: "local-lvm:vm-101-disk-0", Storage: "local-lvm", SizeBytes: 4 << 20},
		{Key: "tpmstate0", Volume: "local-lvm:vm-101-disk-2", Storage: "local-lvm", SizeBytes: 4 << 20},
	}
	if !reflect.DeepEqual(cfg.Disks, wantDisks) {
		t.Errorf("Disks = %+v", cfg.Disks)
	}
}

func TestQemuTemplateConfig(t *testing.T) {
	f := newFakePVE(t, clusteredRoutes())
	cfg, err := f.client(t).QemuConfig(context.Background(), "pve1", 9000)
	if err != nil {
		t.Fatalf("QemuConfig: %v", err)
	}
	if !cfg.Template || cfg.MemoryBytes != 2048<<20 {
		t.Errorf("cfg = %+v", cfg)
	}
	// The cloud-init drive is a cdrom: excluded.
	if len(cfg.Disks) != 1 || cfg.Disks[0].Volume != "local-lvm:base-9000-disk-0" || cfg.Disks[0].SizeBytes != 3<<30 {
		t.Errorf("Disks = %+v", cfg.Disks)
	}
}

func TestLXCConfigFromFixture(t *testing.T) {
	f := newFakePVE(t, clusteredRoutes())
	cfg, err := f.client(t).LXCConfig(context.Background(), "pve1", 200)
	if err != nil {
		t.Fatalf("LXCConfig: %v", err)
	}
	if cfg.Name != "dns" || cfg.Cores != 2 || cfg.CPUs() != 2 || cfg.MemoryBytes != 512<<20 || cfg.OSType != "debian" || cfg.Agent {
		t.Errorf("cfg = %+v", cfg)
	}
	if !reflect.DeepEqual(cfg.Tags, []string{"infra"}) {
		t.Errorf("Tags = %v", cfg.Tags)
	}
	wantNets := []NetDevice{{Key: "net0", Model: "veth", MAC: "bc:24:11:7e:2a:10", Bridge: "vmbr0"}}
	if !reflect.DeepEqual(cfg.Nets, wantNets) {
		t.Errorf("Nets = %+v", cfg.Nets)
	}
	wantDisks := []DiskDevice{
		{Key: "rootfs", Volume: "local-lvm:vm-200-disk-0", Storage: "local-lvm", SizeBytes: 8 << 30},
		{Key: "mp0", Volume: "ceph-pool:vm-200-disk-1", Storage: "ceph-pool", SizeBytes: 2 << 30},
		{Key: "mp1", Volume: "/mnt/pve/shared", Storage: ""},
	}
	if !reflect.DeepEqual(cfg.Disks, wantDisks) {
		t.Errorf("Disks = %+v", cfg.Disks)
	}
}

func TestParseQemuConfigDefaultsAndOrdering(t *testing.T) {
	cfg := parseQemuConfig(map[string]string{
		"scsi10":  "local-lvm:vm-1-disk-10,size=1G",
		"scsi2":   "local-lvm:vm-1-disk-2,size=1G",
		"virtio0": "file=zfs:vm-1-disk-0,size=2G",
		"ide3":    "cdrom,media=cdrom",
		"sata0":   "none",
		"net10":   "vmxnet3=AA:BB:CC:DD:EE:10",
		"net2":    "rtl8139=aa-bb-cc-dd-ee-02,bridge=vmbr2",
		"net3":    "futurenic=AA:BB:CC:DD:EE:03",
		"net4":    "virtio,bridge=vmbr0",
		"tags":    "a, b;c a",
		"agent":   "0",
	})
	if cfg.Cores != 1 || cfg.Sockets != 1 || cfg.MemoryBytes != 512<<20 || cfg.Agent {
		t.Errorf("defaults = %+v", cfg)
	}
	var keys []string
	for _, d := range cfg.Disks {
		keys = append(keys, d.Key)
	}
	if !reflect.DeepEqual(keys, []string{"scsi2", "scsi10", "virtio0"}) {
		t.Errorf("disk order = %v", keys)
	}
	if cfg.Disks[2].Storage != "zfs" {
		t.Errorf("explicit file= not parsed: %+v", cfg.Disks[2])
	}
	wantNets := []NetDevice{
		{Key: "net2", Model: "rtl8139", MAC: "aa:bb:cc:dd:ee:02", Bridge: "vmbr2"},
		{Key: "net3", Model: "futurenic", MAC: "aa:bb:cc:dd:ee:03"},
		{Key: "net4", Model: "virtio", Bridge: "vmbr0"},
		{Key: "net10", Model: "vmxnet3", MAC: "aa:bb:cc:dd:ee:10"},
	}
	if !reflect.DeepEqual(cfg.Nets, wantNets) {
		t.Errorf("Nets = %+v", cfg.Nets)
	}
	if !reflect.DeepEqual(cfg.Tags, []string{"a", "b", "c"}) {
		t.Errorf("Tags = %v", cfg.Tags)
	}
}

func TestParseLXCConfigUnlimitedCores(t *testing.T) {
	cfg := parseLXCConfig(map[string]string{"hostname": "ct", "net0": "name=eth0,hwaddr=00:00:00:00:00:00"})
	if cfg.Cores != 0 || cfg.CPUs() != 0 || cfg.MemoryBytes != 512<<20 {
		t.Errorf("cfg = %+v", cfg)
	}
	if len(cfg.Nets) != 1 || cfg.Nets[0].MAC != "" || cfg.Nets[0].Model != "veth" {
		t.Errorf("Nets = %+v", cfg.Nets)
	}
	if cfg.Tags == nil || cfg.Disks == nil || cfg.Nets == nil {
		t.Error("lists must be non-nil")
	}
}

func TestVolumeStorage(t *testing.T) {
	for in, want := range map[string]string{
		"local-lvm:vm-100-disk-0":                  "local-lvm",
		"local:100/vm-100-disk-0.qcow2":            "local",
		"ceph.pool_1:vm-1-disk-0":                  "ceph.pool_1",
		"/dev/disk/by-id/nvme-Samsung_SSD":         "",
		"/mnt/data":                                "",
		"no-colon":                                 "",
		"1bad:vm-1-disk-0":                         "",
		"local-lvm:base-9000-disk-0/vm-101-disk-0": "local-lvm",
	} {
		if got := volumeStorage(in); got != want {
			t.Errorf("volumeStorage(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestQemuMemoryForms(t *testing.T) {
	for in, want := range map[string]uint64{
		"": 512 << 20, "1024": 1024 << 20, "current=2048": 2048 << 20, "4096.0": 4096 << 20, "junk": 512 << 20,
	} {
		if got := qemuMemoryBytes(in); got != want {
			t.Errorf("qemuMemoryBytes(%q) = %d, want %d", in, got, want)
		}
	}
}
