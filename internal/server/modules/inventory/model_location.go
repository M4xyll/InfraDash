package inventory

import "time"

// Location kinds (locations.kind CHECK constraint).
var locationKinds = []string{"datacenter", "homelab", "office", "cloud", "colocation", "other"}

// Location is the API shape of a location (docs/api.md §3).
type Location struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Kind        string    `json:"kind"`
	Provider    string    `json:"provider"`
	Address     string    `json:"address"`
	City        string    `json:"city"`
	CountryCode string    `json:"country_code"`
	Notes       string    `json:"notes"`
	AssetCount  int       `json:"asset_count"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// locationRequest is the body of POST /locations and PATCH /locations/{id}
// (nil = absent: required on create, unchanged on update).
type locationRequest struct {
	Name        *string `json:"name"`
	Kind        *string `json:"kind"`
	Provider    *string `json:"provider"`
	Address     *string `json:"address"`
	City        *string `json:"city"`
	CountryCode *string `json:"country_code"`
	Notes       *string `json:"notes"`
}

// locationFields are the stored editable fields of a location.
type locationFields struct {
	Name        string
	Kind        string
	Provider    string
	Address     string
	City        string
	CountryCode string
	Notes       string
}
