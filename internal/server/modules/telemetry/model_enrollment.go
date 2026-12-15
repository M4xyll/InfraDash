package telemetry

import (
	"time"

	"github.com/infradash/infradash/internal/server/apitypes"
)

// EnrollmentToken is the API shape of an enrollment token (docs/api.md §6).
// The secret itself is never returned after creation.
type EnrollmentToken struct {
	ID          string             `json:"id"`
	Name        string             `json:"name"`
	TokenPrefix string             `json:"token_prefix"`
	Asset       *apitypes.AssetRef `json:"asset"`
	AssetKind   string             `json:"asset_kind"`
	ParentAsset *apitypes.AssetRef `json:"parent_asset"`
	Location    *apitypes.NamedRef `json:"location"`
	MaxUses     int                `json:"max_uses"`
	UseCount    int                `json:"use_count"`
	ExpiresAt   time.Time          `json:"expires_at"`
	RevokedAt   *time.Time         `json:"revoked_at"`
	CreatedAt   time.Time          `json:"created_at"`
	State       string             `json:"state"`
}

// Enrollment token states (computed, never stored).
const (
	tokenActive    = "active"
	tokenExpired   = "expired"
	tokenExhausted = "exhausted"
	tokenRevoked   = "revoked"
)

// tokenState derives the state of a token at now. A revoked token stays
// "revoked"; a used-up token reads "exhausted" even once expired, which is
// the more useful information for the operator.
func tokenState(revokedAt *time.Time, useCount, maxUses int, expiresAt, now time.Time) string {
	switch {
	case revokedAt != nil:
		return tokenRevoked
	case useCount >= maxUses:
		return tokenExhausted
	case !expiresAt.After(now):
		return tokenExpired
	default:
		return tokenActive
	}
}

// InstallCommands are the one-liners shown with a new enrollment token.
type InstallCommands struct {
	Command          string `json:"command"`
	PremiumCommand   string `json:"premium_command"`
	UninstallCommand string `json:"uninstall_command"`
}

// CreatedEnrollmentToken is the response of POST /agents/enrollment-tokens:
// the only time the secret is visible.
type CreatedEnrollmentToken struct {
	Token   EnrollmentToken `json:"token"`
	Secret  string          `json:"secret"`
	Install InstallCommands `json:"install"`
}

// InstallBinary is a distributed binary listed by GET /agents/install-info.
type InstallBinary struct {
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	Binary string `json:"binary"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// InstallInfo is the response of GET /agents/install-info.
type InstallInfo struct {
	ServerURL string          `json:"server_url"`
	ScriptURL string          `json:"script_url"`
	Version   string          `json:"version"`
	Binaries  []InstallBinary `json:"binaries"`
}

// createTokenRequest is the body of POST /agents/enrollment-tokens.
type createTokenRequest struct {
	Name           *string `json:"name"`
	AssetID        *string `json:"asset_id"`
	AssetKind      *string `json:"asset_kind"`
	ParentAssetID  *string `json:"parent_asset_id"`
	LocationID     *string `json:"location_id"`
	MaxUses        *int    `json:"max_uses"`
	ExpiresInHours *int    `json:"expires_in_hours"`
}

// Enrollment token request bounds and defaults (docs/api.md §6).
const (
	defaultMaxUses        = 1
	maxMaxUses            = 1000
	defaultExpiresInHours = 24
	maxExpiresInHours     = 720
	maxTokenNameLen       = 128
	// maxListedTokens bounds GET /agents/enrollment-tokens (not paginated).
	maxListedTokens = 1000
)
