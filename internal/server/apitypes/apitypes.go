// Package apitypes holds small JSON shapes shared by several modules
// (docs/api.md). Module-specific resources live in their module.
package apitypes

// AssetRef is a compact reference to an asset.
type AssetRef struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// NamedRef is {id, name}, used for locations, pools, targets, subnets...
type NamedRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// AgentBrief is the agent summary embedded in assets.
type AgentBrief struct {
	ID         string  `json:"id"`
	Status     string  `json:"status"`
	Online     bool    `json:"online"`
	Version    string  `json:"version"`
	LastSeenAt *string `json:"last_seen_at"`
}

// OKMessage is the {ok, message} shape of test/sync endpoints.
type OKMessage struct {
	OK      bool           `json:"ok"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}
