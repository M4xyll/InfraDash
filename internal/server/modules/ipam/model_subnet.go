package ipam

import (
	"time"

	"github.com/M4xyll/InfraDash/internal/server/apitypes"
)

// SubnetUsage is the occupation of a subnet (docs/api.md §4). Size and Free
// are decimal strings because IPv6 subnets exceed every JSON number. When the
// subnet owns ranges, Usable is not exposed (the frontend derives it from
// Size - NotOurs) and Free counts only the addresses inside the ranges.
type SubnetUsage struct {
	Size           string  `json:"size"`
	Assigned       int     `json:"assigned"`
	Reserved       int     `json:"reserved"`
	DHCP           int     `json:"dhcp"`
	Deprecated     int     `json:"deprecated"`
	Free           string  `json:"free"`
	NotOurs        string  `json:"not_ours,omitempty"` // addresses outside the owned ranges
	UtilizationPct float64 `json:"utilization_pct"`
}

// Subnet is the API representation of an ip_subnets row.
type Subnet struct {
	ID             string             `json:"id"`
	CIDR           string             `json:"cidr"`
	Version        int                `json:"version"`
	Name           string             `json:"name"`
	Description    string             `json:"description"`
	Location       *apitypes.NamedRef `json:"location"`
	RoutedTo       *apitypes.AssetRef `json:"routed_to"`
	VLANID         *int               `json:"vlan_id"`
	Gateway        *string            `json:"gateway"`
	DNSServers     []string           `json:"dns_servers"`
	IsPublic       bool               `json:"is_public"`
	Tags           []string           `json:"tags"`
	ParentSubnetID *string            `json:"parent_subnet_id"`
	// Owned ranges: when non-empty, only the addresses inside them are ours
	// to allocate; the rest of the subnet is "not ours".
	Ranges    []SubnetRange `json:"ranges"`
	Usage     SubnetUsage   `json:"usage"`
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt time.Time     `json:"updated_at"`
}

// FamilyUsage is the per-family block of the summary.
type FamilyUsage struct {
	Size           string  `json:"size"`
	Assigned       int     `json:"assigned"`
	Reserved       int     `json:"reserved"`
	DHCP           int     `json:"dhcp"`
	Free           string  `json:"free"`
	NotOurs        string  `json:"not_ours,omitempty"`
	UtilizationPct float64 `json:"utilization_pct"`
}

// Summary is the body of GET /ipam/summary.
type Summary struct {
	Subnets          int         `json:"subnets"`
	Addresses        int         `json:"addresses"`
	V4               FamilyUsage `json:"v4"`
	V6               FamilyUsage `json:"v6"`
	PublicV4Assigned int         `json:"public_v4_assigned"`
}

// SubnetSlot is one address of the subnet grid (IPv4 only).
type SubnetSlot struct {
	Address string     `json:"address"`
	Status  string     `json:"status"`
	IP      *IPAddress `json:"ip"`
}

// Slot statuses besides the recorded IPStatus values.
const (
	slotFree      = "free"
	slotNetwork   = "network"
	slotBroadcast = "broadcast"
	slotGateway   = "gateway"
	// slotNotOurs marks an address of a subnet that has owned ranges but
	// falls outside all of them: it is not allocatable by us.
	slotNotOurs = "not_ours"
)

// subnetCreateRequest is the body of POST /ipam/subnets.
type subnetCreateRequest struct {
	CIDR            string   `json:"cidr"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	LocationID      *string  `json:"location_id"`
	RoutedToAssetID *string  `json:"routed_to_asset_id"`
	VLANID          *int     `json:"vlan_id"`
	Gateway         *string  `json:"gateway"`
	DNSServers      []string `json:"dns_servers"`
	IsPublic        bool     `json:"is_public"`
	Tags            []string `json:"tags"`
}

// subnetPatchRequest is the body of PATCH /ipam/subnets/{id}. Absent fields
// are kept; nullable fields accept an explicit null to clear them. cidr is
// accepted only when unchanged (clients may send the whole object back).
type subnetPatchRequest struct {
	CIDR            *string            `json:"cidr"`
	Name            *string            `json:"name"`
	Description     *string            `json:"description"`
	LocationID      nullable[string]   `json:"location_id"`
	RoutedToAssetID nullable[string]   `json:"routed_to_asset_id"`
	VLANID          nullable[int]      `json:"vlan_id"`
	Gateway         nullable[string]   `json:"gateway"`
	DNSServers      nullable[[]string] `json:"dns_servers"`
	IsPublic        *bool              `json:"is_public"`
	Tags            nullable[[]string] `json:"tags"`
}

// subnetFields are the validated, normalised editable values of a subnet.
type subnetFields struct {
	CIDR            string // normalised network/bits
	Name            string
	Description     string
	LocationID      *string
	RoutedToAssetID *string
	VLANID          *int
	Gateway         *string
	DNSServers      []string
	IsPublic        bool
	Tags            []string
}
