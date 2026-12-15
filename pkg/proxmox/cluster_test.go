package proxmox

import (
	"context"
	"reflect"
	"testing"
)

func TestClusterStatusClustered(t *testing.T) {
	c := newFakePVE(t, clusteredRoutes()).client(t)
	ctx := context.Background()
	st, err := c.ClusterStatus(ctx)
	if err != nil {
		t.Fatalf("ClusterStatus: %v", err)
	}
	if len(st) != 4 || st[0].Type != "cluster" || !st[0].Quorate || st[0].Nodes != 3 || st[0].Version != 7 {
		t.Fatalf("status = %+v", st)
	}
	if n := st[1]; n.Name != "pve1" || !n.Local || !n.Online || n.NodeID != 1 || n.IP != "10.0.0.11" {
		t.Errorf("pve1 = %+v", n)
	}
	if st[3].Online {
		t.Errorf("pve3 should be offline")
	}
	name, err := c.ClusterName(ctx)
	if err != nil || name != "homelab" {
		t.Errorf("ClusterName = %q, %v", name, err)
	}
	local, err := c.LocalNode(ctx)
	if err != nil || local != "pve1" {
		t.Errorf("LocalNode = %q, %v", local, err)
	}
}

func TestClusterStatusStandalone(t *testing.T) {
	c := newFakePVE(t, standaloneRoutes()).client(t)
	name, err := c.ClusterName(context.Background())
	if err != nil || name != "" {
		t.Errorf("ClusterName = %q, %v; want empty", name, err)
	}
	local, err := c.LocalNode(context.Background())
	if err != nil || local != "pve" {
		t.Errorf("LocalNode = %q, %v", local, err)
	}
}

func TestSummarizeClusterStatusWithoutLocalFlag(t *testing.T) {
	name, local := summarizeClusterStatus([]ClusterStatusEntry{{Type: "node", Name: "solo"}})
	if name != "" || local != "solo" {
		t.Errorf("got %q %q", name, local)
	}
	name, local = summarizeClusterStatus([]ClusterStatusEntry{
		{Type: "cluster", Name: "c"}, {Type: "node", Name: "a"}, {Type: "node", Name: "b"},
	})
	if name != "c" || local != "" {
		t.Errorf("got %q %q", name, local)
	}
}

func TestNodes(t *testing.T) {
	nodes, err := newFakePVE(t, clusteredRoutes()).client(t).Nodes(context.Background())
	if err != nil {
		t.Fatalf("Nodes: %v", err)
	}
	var names []string
	for _, n := range nodes {
		names = append(names, n.Name)
	}
	if !reflect.DeepEqual(names, []string{"pve1", "pve2", "pve3"}) {
		t.Fatalf("names = %v (must be sorted)", names)
	}
	if n := nodes[0]; !n.Online() || n.MaxCPU != 32 || n.MaxMem != 134850355200 || n.Uptime != 1209600 || n.SSLFingerprint == "" {
		t.Errorf("pve1 = %+v", n)
	}
	if nodes[2].Online() || nodes[2].MaxMem != 0 {
		t.Errorf("pve3 = %+v", nodes[2])
	}
}

func TestNodeStatus(t *testing.T) {
	st, err := newFakePVE(t, clusteredRoutes()).client(t).NodeStatus(context.Background(), "pve1")
	if err != nil {
		t.Fatalf("NodeStatus: %v", err)
	}
	if st.CPUInfo.CPUs != 32 || st.CPUInfo.Cores != 16 || st.CPUInfo.Sockets != 1 || st.CPUInfo.MHz != 3700 ||
		st.CPUInfo.Model != "AMD Ryzen 9 7950X 16-Core Processor" {
		t.Errorf("cpuinfo = %+v", st.CPUInfo)
	}
	if st.LoadAvg != [3]float64{0.52, 0.48, 0.41} || st.Uptime != 1209600 || st.IOWait != 0.0012 {
		t.Errorf("load/uptime/wait = %v %d %v", st.LoadAvg, st.Uptime, st.IOWait)
	}
	if st.Memory.Total != 134850355200 || st.Swap.Total != 8589930496 || st.RootFS.Avail != 85829341184 {
		t.Errorf("memory/swap/rootfs = %+v %+v %+v", st.Memory, st.Swap, st.RootFS)
	}
	if st.PVEVersion != "pve-manager/8.3.2/3e76eec21c4a14a7" || st.KernelVersion == "" {
		t.Errorf("versions = %q %q", st.PVEVersion, st.KernelVersion)
	}
}

func TestClusterResources(t *testing.T) {
	c := newFakePVE(t, clusteredRoutes()).client(t)
	vms, err := c.ClusterResources(context.Background(), ResourceTypeVM)
	if err != nil {
		t.Fatalf("ClusterResources(vm): %v", err)
	}
	if len(vms) != 6 {
		t.Fatalf("got %d guests", len(vms))
	}
	web := vms[0]
	if !web.IsGuest() || web.VMID != 100 || web.Node != "pve1" || web.MaxCPU != 4 || web.NetIn != 1073741824 ||
		!reflect.DeepEqual(web.Tags, []string{"prod", "web"}) || web.Template {
		t.Errorf("web-01 = %+v", web)
	}
	// db-01 is served with every number as a string.
	db := vms[4]
	if db.VMID != 102 || db.MaxCPU != 8 || db.MaxMem != 17179869184 || db.Uptime != 432000 || db.DiskWrite != 14680064 {
		t.Errorf("db-01 = %+v", db)
	}
	if !vms[2].Template {
		t.Error("vmid 9000 should be a template")
	}

	storage, err := c.ClusterResources(context.Background(), ResourceTypeStorage)
	if err != nil {
		t.Fatalf("ClusterResources(storage): %v", err)
	}
	if len(storage) != 2 || storage[1].Storage != "ceph-pool" || !storage[1].Shared || storage[1].PluginType != "rbd" ||
		!reflect.DeepEqual(storage[1].Content, []string{"images", "rootdir"}) || storage[1].IsGuest() {
		t.Errorf("storage = %+v", storage)
	}
}

func TestNodeStorage(t *testing.T) {
	list, err := newFakePVE(t, clusteredRoutes()).client(t).NodeStorage(context.Background(), "pve1")
	if err != nil {
		t.Fatalf("NodeStorage: %v", err)
	}
	byID := map[string]StorageStatus{}
	for _, s := range list {
		byID[s.Storage] = s
	}
	lvm := byID["local-lvm"]
	if lvm.Type != "lvmthin" || lvm.Total != 1879048192000 || lvm.Used != 268435456000 || lvm.Avail != 1610612736000 ||
		!lvm.Active || !lvm.Enabled || lvm.Shared || !reflect.DeepEqual(lvm.Content, []string{"images", "rootdir"}) {
		t.Errorf("local-lvm = %+v", lvm)
	}
	if nfs := byID["nfs-backup"]; nfs.Active || !nfs.Enabled || !nfs.Shared || nfs.Total != 0 {
		t.Errorf("nfs-backup = %+v", nfs)
	}
	if old := byID["old-dir"]; old.Enabled {
		t.Errorf("old-dir should be disabled: %+v", old)
	}
	if list[0].Storage != "ceph-pool" {
		t.Errorf("storage must be sorted by id, got %s first", list[0].Storage)
	}
}

func TestStoragePoolType(t *testing.T) {
	for in, want := range map[string]string{
		"dir": "dir", "lvmthin": "lvm-thin", "zfspool": "zfs", "rbd": "ceph", "cephfs": "ceph",
		"iscsidirect": "iscsi", "pbs": "pbs", "glusterfs": "other", "esxi": "other", "": "other",
	} {
		if got := StoragePoolType(in); got != want {
			t.Errorf("StoragePoolType(%q) = %q, want %q", in, got, want)
		}
	}
}
