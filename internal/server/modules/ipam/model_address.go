package ipam

import (
	"time"

	"github.com/M4xyll/InfraDash/internal/server/apitypes"
)

// IP address statuses (ip_addresses.status).
const (
	statusAssigned   = "assigned"
	statusReserved   = "reserved"
	statusDHCP       = "dhcp"
	statusDeprecated = "deprecated"
)

var ipStatuses = []string{statusAssigned, statusReserved, statusDHCP, statusDeprecated}

// Row sources (ip_addresses.source).
const (
	sourceManual  = "manual"
	sourceAgent   = "agent"
	sourceProxmox = "proxmox"
)

var sources = []string{sourceManual, sourceAgent, sourceProxmox}

// SubnetRef is the compact subnet reference embedded in IPAddress.
type SubnetRef struct {
	ID   string `json:"id"`
	CIDR string `json:"cidr"`
	Name string `json:"name"`
}

// IPAddress is the API representation of an ip_addresses row.
type IPAddress struct {
	ID            string             `json:"id"`
	Address       string             `json:"address"`
	Version       int                `json:"version"`
	Status        string             `json:"status"`
	Subnet        *SubnetRef         `json:"subnet"`
	Asset         *apitypes.AssetRef `json:"asset"`
	InterfaceName string             `json:"interface_name"`
	IsPrimary     bool               `json:"is_primary"`
	DNSName       string             `json:"dns_name"`
	MAC           string             `json:"mac"`
	Description   string             `json:"description"`
	ReservedUntil *time.Time         `json:"reserved_until"`
	Source        string             `json:"source"`
	CreatedAt     time.Time          `json:"created_at"`
	UpdatedAt     time.Time          `json:"updated_at"`
}

// addressCreateRequest is the body of POST /ipam/addresses.
type addressCreateRequest struct {
	Address       string     `json:"address"`
	Status        string     `json:"status"`
	AssetID       *string    `json:"asset_id"`
	InterfaceName string     `json:"interface_name"`
	IsPrimary     bool       `json:"is_primary"`
	DNSName       string     `json:"dns_name"`
	MAC           string     `json:"mac"`
	Description   string     `json:"description"`
	ReservedUntil *time.Time `json:"reserved_until"`
	// OverrideOwned records the address even when it falls outside the owned
	// ranges of its subnet ("not ours"): a deliberate, confirmed exception.
	OverrideOwned bool `json:"override_owned"`
}

// addressPatchRequest is the body of PATCH /ipam/addresses/{id}. source is
// only accepted as "manual": it converts a discovered row into a manual one,
// which is the only way to edit a discovered row.
type addressPatchRequest struct {
	Address       *string             `json:"address"`
	Status        *string             `json:"status"`
	AssetID       nullable[string]    `json:"asset_id"`
	InterfaceName *string             `json:"interface_name"`
	IsPrimary     *bool               `json:"is_primary"`
	DNSName       *string             `json:"dns_name"`
	MAC           *string             `json:"mac"`
	Description   *string             `json:"description"`
	ReservedUntil nullable[time.Time] `json:"reserved_until"`
	Source        *string             `json:"source"`
	// OverrideOwned accepts a row outside the owned ranges of its subnet,
	// including converting a discovered "not ours" row to manual.
	OverrideOwned *bool `json:"override_owned"`
}

// allocateRequest is the body of POST /ipam/subnets/{id}/allocate.
type allocateRequest struct {
	Status      string  `json:"status"`
	AssetID     *string `json:"asset_id"`
	Description string  `json:"description"`
	DNSName     string  `json:"dns_name"`
	IsPrimary   bool    `json:"is_primary"`
}

// addressFields are the validated, normalised values of an address row.
type addressFields struct {
	Address       string // canonical host address
	Version       int
	Status        string
	AssetID       *string
	InterfaceName string
	IsPrimary     bool
	DNSName       string
	MAC           string
	Description   string
	ReservedUntil *time.Time
	Source        string
}
