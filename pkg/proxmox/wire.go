package proxmox

// Wire structs mirror the JSON returned by the API with defensive flex types;
// they are converted into the clean exported types right after decoding so the
// rest of the package (and callers) never deal with representation quirks.

type wireVersion struct {
	Version flexString `json:"version"`
	Release flexString `json:"release"`
	RepoID  flexString `json:"repoid"`
}

func (w wireVersion) toVersion() *VersionInfo {
	return &VersionInfo{Version: string(w.Version), Release: string(w.Release), RepoID: string(w.RepoID)}
}

type wireClusterStatus struct {
	Type    flexString `json:"type"`
	ID      flexString `json:"id"`
	Name    flexString `json:"name"`
	IP      flexString `json:"ip"`
	NodeID  flexInt    `json:"nodeid"`
	Local   flexBool   `json:"local"`
	Online  flexBool   `json:"online"`
	Quorate flexBool   `json:"quorate"`
	Nodes   flexInt    `json:"nodes"`
	Version flexInt    `json:"version"`
}

func (w wireClusterStatus) toEntry() ClusterStatusEntry {
	return ClusterStatusEntry{
		Type: string(w.Type), ID: string(w.ID), Name: string(w.Name), IP: string(w.IP),
		NodeID: int(w.NodeID), Local: bool(w.Local), Online: bool(w.Online),
		Quorate: bool(w.Quorate), Nodes: int(w.Nodes), Version: int(w.Version),
	}
}

type wireNode struct {
	Node           flexString `json:"node"`
	Status         flexString `json:"status"`
	CPU            flexFloat  `json:"cpu"`
	MaxCPU         flexInt    `json:"maxcpu"`
	Mem            flexUint   `json:"mem"`
	MaxMem         flexUint   `json:"maxmem"`
	Disk           flexUint   `json:"disk"`
	MaxDisk        flexUint   `json:"maxdisk"`
	Uptime         flexUint   `json:"uptime"`
	SSLFingerprint flexString `json:"ssl_fingerprint"`
}

func (w wireNode) toNode() Node {
	return Node{
		Name: string(w.Node), Status: string(w.Status), CPU: float64(w.CPU), MaxCPU: int(w.MaxCPU),
		Mem: uint64(w.Mem), MaxMem: uint64(w.MaxMem), Disk: uint64(w.Disk), MaxDisk: uint64(w.MaxDisk),
		Uptime: uint64(w.Uptime), SSLFingerprint: string(w.SSLFingerprint),
	}
}

type wireResource struct {
	ID         flexString `json:"id"`
	Type       flexString `json:"type"`
	Node       flexString `json:"node"`
	VMID       flexInt    `json:"vmid"`
	Name       flexString `json:"name"`
	Status     flexString `json:"status"`
	Template   flexBool   `json:"template"`
	Tags       flexString `json:"tags"`
	Pool       flexString `json:"pool"`
	HAState    flexString `json:"hastate"`
	Lock       flexString `json:"lock"`
	CPU        flexFloat  `json:"cpu"`
	MaxCPU     flexFloat  `json:"maxcpu"`
	Mem        flexUint   `json:"mem"`
	MaxMem     flexUint   `json:"maxmem"`
	Disk       flexUint   `json:"disk"`
	MaxDisk    flexUint   `json:"maxdisk"`
	NetIn      flexUint   `json:"netin"`
	NetOut     flexUint   `json:"netout"`
	DiskRead   flexUint   `json:"diskread"`
	DiskWrite  flexUint   `json:"diskwrite"`
	Uptime     flexUint   `json:"uptime"`
	Storage    flexString `json:"storage"`
	PluginType flexString `json:"plugintype"`
	Content    flexString `json:"content"`
	Shared     flexBool   `json:"shared"`
}

func (w wireResource) toResource() Resource {
	return Resource{
		ID: string(w.ID), Type: string(w.Type), Node: string(w.Node), VMID: int(w.VMID),
		Name: string(w.Name), Status: string(w.Status), Template: bool(w.Template),
		Tags: splitTags(string(w.Tags)), Pool: string(w.Pool), HAState: string(w.HAState), Lock: string(w.Lock),
		CPU: float64(w.CPU), MaxCPU: float64(w.MaxCPU),
		Mem: uint64(w.Mem), MaxMem: uint64(w.MaxMem), Disk: uint64(w.Disk), MaxDisk: uint64(w.MaxDisk),
		NetIn: uint64(w.NetIn), NetOut: uint64(w.NetOut), DiskRead: uint64(w.DiskRead), DiskWrite: uint64(w.DiskWrite),
		Uptime:  uint64(w.Uptime),
		Storage: string(w.Storage), PluginType: string(w.PluginType),
		Content: splitContent(string(w.Content)), Shared: bool(w.Shared),
	}
}

type wireMemory struct {
	Total flexUint `json:"total"`
	Used  flexUint `json:"used"`
	Free  flexUint `json:"free"`
	Avail flexUint `json:"avail"`
}

type wireNodeStatus struct {
	Uptime     flexUint    `json:"uptime"`
	CPU        flexFloat   `json:"cpu"`
	Wait       flexFloat   `json:"wait"`
	LoadAvg    []flexFloat `json:"loadavg"`
	KVersion   flexString  `json:"kversion"`
	PVEVersion flexString  `json:"pveversion"`
	CPUInfo    struct {
		Model   flexString `json:"model"`
		CPUs    flexInt    `json:"cpus"`
		Cores   flexInt    `json:"cores"`
		Sockets flexInt    `json:"sockets"`
		MHz     flexFloat  `json:"mhz"`
	} `json:"cpuinfo"`
	Memory wireMemory `json:"memory"`
	Swap   wireMemory `json:"swap"`
	RootFS wireMemory `json:"rootfs"`
}

func (w wireNodeStatus) toNodeStatus() *NodeStatus {
	st := &NodeStatus{
		Uptime: uint64(w.Uptime), CPU: float64(w.CPU), IOWait: float64(w.Wait),
		KernelVersion: string(w.KVersion), PVEVersion: string(w.PVEVersion),
		CPUInfo: CPUInfo{
			Model: string(w.CPUInfo.Model), CPUs: int(w.CPUInfo.CPUs), Cores: int(w.CPUInfo.Cores),
			Sockets: int(w.CPUInfo.Sockets), MHz: float64(w.CPUInfo.MHz),
		},
		Memory: MemoryUsage{Total: uint64(w.Memory.Total), Used: uint64(w.Memory.Used), Free: uint64(w.Memory.Free)},
		Swap:   MemoryUsage{Total: uint64(w.Swap.Total), Used: uint64(w.Swap.Used), Free: uint64(w.Swap.Free)},
		RootFS: DiskUsage{Total: uint64(w.RootFS.Total), Used: uint64(w.RootFS.Used), Avail: uint64(w.RootFS.Avail)},
	}
	for i := 0; i < len(w.LoadAvg) && i < len(st.LoadAvg); i++ {
		st.LoadAvg[i] = float64(w.LoadAvg[i])
	}
	return st
}

type wireStorage struct {
	Storage flexString `json:"storage"`
	Type    flexString `json:"type"`
	Content flexString `json:"content"`
	Total   flexUint   `json:"total"`
	Used    flexUint   `json:"used"`
	Avail   flexUint   `json:"avail"`
	Shared  flexBool   `json:"shared"`
	Enabled *flexBool  `json:"enabled"` // nil: field absent, storage is enabled
	Active  flexBool   `json:"active"`
}

func (w wireStorage) toStorageStatus() StorageStatus {
	return StorageStatus{
		Storage: string(w.Storage), Type: string(w.Type), Content: splitContent(string(w.Content)),
		Total: uint64(w.Total), Used: uint64(w.Used), Avail: uint64(w.Avail),
		Shared: bool(w.Shared), Enabled: w.Enabled == nil || bool(*w.Enabled), Active: bool(w.Active),
	}
}
