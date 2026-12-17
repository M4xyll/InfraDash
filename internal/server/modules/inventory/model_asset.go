package inventory

import (
	"time"

	"github.com/M4xyll/InfraDash/internal/server/apitypes"
	"github.com/M4xyll/InfraDash/internal/server/events"
)

// Asset kinds, statuses and sources (assets CHECK constraints).
const (
	kindServer    = "server"
	kindVM        = "vm"
	kindContainer = "container"

	sourceManual = "manual"
)

var (
	assetKinds    = []string{kindServer, kindVM, kindContainer}
	assetStatuses = []string{"up", "down", "degraded", "unknown", "maintenance", "monitoring_off"}
	assetSources  = []string{sourceManual, "agent", "proxmox"}
)

// Asset is the API shape of an asset (docs/api.md §3).
type Asset struct {
	ID                    string               `json:"id"`
	Kind                  string               `json:"kind"`
	Subtype               string               `json:"subtype"`
	ParentID              *string              `json:"parent_id"`
	LocationID            *string              `json:"location_id"`
	Name                  string               `json:"name"`
	Hostname              string               `json:"hostname"`
	Description           string               `json:"description"`
	Tags                  []string             `json:"tags"`
	Provider              string               `json:"provider"`
	OS                    string               `json:"os"`
	CPUModel              string               `json:"cpu_model"`
	CPUCores              *int64               `json:"cpu_cores"`
	MemoryBytes           *int64               `json:"memory_bytes"`
	DiskBytes             *int64               `json:"disk_bytes"`
	BandwidthCapacityMbps *int64               `json:"bandwidth_capacity_mbps"`
	Hypervisor            string               `json:"hypervisor"`
	Image                 string               `json:"image"`
	Source                string               `json:"source"`
	ExternalRef           *string              `json:"external_ref"`
	DiscoveredState       string               `json:"discovered_state"`
	Status                string               `json:"status"`
	StatusReason          string               `json:"status_reason"`
	StatusChangedAt       *time.Time           `json:"status_changed_at"`
	Maintenance           bool                 `json:"maintenance"`
	Monitoring            bool                 `json:"monitoring"`
	MonthlyCostCents      *int64               `json:"monthly_cost_cents"`
	Currency              string               `json:"currency"`
	ManagementURL         string               `json:"management_url"`
	Attributes            map[string]string    `json:"attributes"`
	PrimaryIP             *string              `json:"primary_ip"`
	Agent                 *apitypes.AgentBrief `json:"agent"`
	Parent                *apitypes.AssetRef   `json:"parent"`
	Location              *apitypes.NamedRef   `json:"location"`
	ChildrenCount         int                  `json:"children_count"`
	Live                  *events.LiveMetrics  `json:"live"`
	CreatedAt             time.Time            `json:"created_at"`
	UpdatedAt             time.Time            `json:"updated_at"`
}

// AssetInterface is a network interface last reported for an asset.
type AssetInterface struct {
	Name      string    `json:"name"`
	MAC       string    `json:"mac"`
	Addresses []string  `json:"addresses"`
	MTU       *int64    `json:"mtu"`
	SpeedMbps *int64    `json:"speed_mbps"`
	IsUp      bool      `json:"is_up"`
	IsUplink  bool      `json:"is_uplink"`
	IsVirtual bool      `json:"is_virtual"`
	RxBps     int64     `json:"rx_bps"`
	TxBps     int64     `json:"tx_bps"`
	UpdatedAt time.Time `json:"updated_at"`
}

// AssetFilesystem is a filesystem last reported for an asset.
type AssetFilesystem struct {
	Mountpoint string    `json:"mountpoint"`
	Device     string    `json:"device"`
	FSType     string    `json:"fstype"`
	TotalBytes int64     `json:"total_bytes"`
	UsedBytes  int64     `json:"used_bytes"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// AssetDetail is GET /assets/{id}: the asset plus its hierarchy and host
// facts. Data owned by other modules is served by their own endpoints.
type AssetDetail struct {
	Asset
	Ancestors   []apitypes.AssetRef `json:"ancestors"` // root first
	Children    []Asset             `json:"children"`  // direct children
	Interfaces  []AssetInterface    `json:"interfaces"`
	Filesystems []AssetFilesystem   `json:"filesystems"`
}

// TreeNode is one asset of GET /assets/tree.
type TreeNode struct {
	ID       string     `json:"id"`
	Kind     string     `json:"kind"`
	Subtype  string     `json:"subtype"`
	Name     string     `json:"name"`
	Status   string     `json:"status"`
	Children []TreeNode `json:"children"`
}

// LocationTree groups the root assets of a location.
type LocationTree struct {
	Location Location   `json:"location"`
	Assets   []TreeNode `json:"assets"`
}

// AssetTree is GET /assets/tree.
type AssetTree struct {
	Locations  []LocationTree `json:"locations"`
	Unassigned []TreeNode     `json:"unassigned"`
}

// TagCount is one item of GET /assets/tags.
type TagCount struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

// createAssetRequest is the body of POST /assets.
type createAssetRequest struct {
	Kind                  string            `json:"kind"`
	Subtype               string            `json:"subtype"`
	ParentID              *string           `json:"parent_id"`
	LocationID            *string           `json:"location_id"`
	Name                  string            `json:"name"`
	Hostname              string            `json:"hostname"`
	Description           string            `json:"description"`
	Tags                  []string          `json:"tags"`
	Provider              string            `json:"provider"`
	OS                    string            `json:"os"`
	CPUModel              string            `json:"cpu_model"`
	CPUCores              *int64            `json:"cpu_cores"`
	MemoryBytes           *int64            `json:"memory_bytes"`
	DiskBytes             *int64            `json:"disk_bytes"`
	BandwidthCapacityMbps *int64            `json:"bandwidth_capacity_mbps"`
	Hypervisor            string            `json:"hypervisor"`
	Image                 string            `json:"image"`
	Maintenance           bool              `json:"maintenance"`
	Monitoring            bool              `json:"monitoring"`
	MonthlyCostCents      *int64            `json:"monthly_cost_cents"`
	Currency              string            `json:"currency"`
	ManagementURL         string            `json:"management_url"`
	Attributes            map[string]string `json:"attributes"`
}

// updateAssetRequest is the body of PATCH /assets/{id}. Non-nullable fields
// use pointers (absent or null = unchanged); nullable ones use nullable so an
// explicit null clears them. kind is accepted only to report it as immutable.
type updateAssetRequest struct {
	Kind                  *string            `json:"kind"`
	Subtype               *string            `json:"subtype"`
	ParentID              nullable[string]   `json:"parent_id"`
	LocationID            nullable[string]   `json:"location_id"`
	Name                  *string            `json:"name"`
	Hostname              *string            `json:"hostname"`
	Description           *string            `json:"description"`
	Tags                  *[]string          `json:"tags"`
	Provider              *string            `json:"provider"`
	OS                    *string            `json:"os"`
	CPUModel              *string            `json:"cpu_model"`
	CPUCores              nullable[int64]    `json:"cpu_cores"`
	MemoryBytes           nullable[int64]    `json:"memory_bytes"`
	DiskBytes             nullable[int64]    `json:"disk_bytes"`
	BandwidthCapacityMbps nullable[int64]    `json:"bandwidth_capacity_mbps"`
	Hypervisor            *string            `json:"hypervisor"`
	Image                 *string            `json:"image"`
	Maintenance           *bool              `json:"maintenance"`
	Monitoring            *bool              `json:"monitoring"`
	MonthlyCostCents      nullable[int64]    `json:"monthly_cost_cents"`
	Currency              *string            `json:"currency"`
	ManagementURL         *string            `json:"management_url"`
	Attributes            *map[string]string `json:"attributes"`
}

// assetFields are the stored editable fields of an asset, the common ground
// of create (built from the request) and update (current row + patch).
type assetFields struct {
	Kind                  string
	Subtype               string
	ParentID              *string
	LocationID            *string
	Name                  string
	Hostname              string
	Description           string
	Tags                  []string
	Provider              string
	OS                    string
	CPUModel              string
	CPUCores              *int64
	MemoryBytes           *int64
	DiskBytes             *int64
	BandwidthCapacityMbps *int64
	Hypervisor            string
	Image                 string
	Maintenance           bool
	Monitoring            bool
	MonthlyCostCents      *int64
	Currency              string
	ManagementURL         string
	Attributes            map[string]string
}

// assetState is the current stored state of an asset, loaded FOR UPDATE.
type assetState struct {
	ID          string
	Source      string
	ExternalRef *string
	Fields      assetFields
}

// discovered reports whether discovery owns the runtime fields of the asset.
func (s *assetState) discovered() bool { return s.Source != sourceManual }

// discoveredChild reports whether discovery also owns the placement of the
// asset: Proxmox guests and Docker containers are attached by reconciliation
// to the host reporting them (identified by their external reference). A VM
// enrolled with its own agent has no external reference and stays movable.
func (s *assetState) discoveredChild() bool {
	return s.discovered() && s.Fields.Kind != kindServer && s.ExternalRef != nil
}
