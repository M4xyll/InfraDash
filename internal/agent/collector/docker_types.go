package collector

import "time"

// Docker Engine API wire types: only the fields the agent uses. Container
// labels and environment are deliberately absent so they are never decoded,
// kept in memory or sent (they frequently contain secrets).

// dockerContainer is one item of GET /containers/json?all=1.
type dockerContainer struct {
	ID      string       `json:"Id"`
	Names   []string     `json:"Names"`
	Image   string       `json:"Image"`
	State   string       `json:"State"`
	Status  string       `json:"Status"`
	Created int64        `json:"Created"` // unix seconds
	Ports   []dockerPort `json:"Ports"`
}

// dockerPort is a published or exposed port.
type dockerPort struct {
	IP          string `json:"IP"`
	PrivatePort uint16 `json:"PrivatePort"`
	PublicPort  uint16 `json:"PublicPort"`
	Type        string `json:"Type"`
}

// dockerStats is the answer of GET /containers/{id}/stats?stream=false&one-shot=true.
type dockerStats struct {
	Read        time.Time                 `json:"read"`
	CPUStats    dockerCPUStats            `json:"cpu_stats"`
	PreCPUStats dockerCPUStats            `json:"precpu_stats"`
	MemoryStats dockerMemoryStats         `json:"memory_stats"`
	Networks    map[string]dockerNetStats `json:"networks"`
	BlkioStats  dockerBlkioStats          `json:"blkio_stats"`
}

type dockerCPUStats struct {
	CPUUsage struct {
		TotalUsage  uint64   `json:"total_usage"`
		PercpuUsage []uint64 `json:"percpu_usage"`
	} `json:"cpu_usage"`
	SystemUsage uint64 `json:"system_cpu_usage"`
	OnlineCPUs  uint32 `json:"online_cpus"`
}

type dockerMemoryStats struct {
	Usage uint64            `json:"usage"`
	Limit uint64            `json:"limit"`
	Stats map[string]uint64 `json:"stats"`
}

type dockerNetStats struct {
	RxBytes uint64 `json:"rx_bytes"`
	TxBytes uint64 `json:"tx_bytes"`
}

type dockerBlkioStats struct {
	IOServiceBytesRecursive []dockerBlkioEntry `json:"io_service_bytes_recursive"`
}

type dockerBlkioEntry struct {
	Op    string `json:"op"`
	Value uint64 `json:"value"`
}

// dockerVersion is the subset of GET /version used to name the runtime.
type dockerVersion struct {
	Platform struct {
		Name string `json:"Name"`
	} `json:"Platform"`
	Components []struct {
		Name string `json:"Name"`
	} `json:"Components"`
}
