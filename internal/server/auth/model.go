package auth

import "time"

// Wire names shared with the web client and other server packages.
const (
	// SessionCookieName is the cookie carrying the session token.
	SessionCookieName = "infradash_session"
	// CSRFHeaderName must carry the session CSRF token on unsafe methods.
	CSRFHeaderName = "X-CSRF-Token"
	// APITokenPrefix prefixes every API/kiosk bearer token.
	APITokenPrefix = "idt_"
)

// Token kinds (api_tokens.kind).
const (
	TokenKindAPI   = "api"
	TokenKindKiosk = "kiosk"
)

// RoleRef is the compact role reference embedded in User.
type RoleRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// User is the API representation of a user account (docs/api.md §1).
type User struct {
	ID                 string     `json:"id"`
	Email              string     `json:"email"`
	Username           string     `json:"username"`
	DisplayName        string     `json:"display_name"`
	Role               RoleRef    `json:"role"`
	IsActive           bool       `json:"is_active"`
	TOTPEnabled        bool       `json:"totp_enabled"`
	Locale             string     `json:"locale"`
	MustChangePassword bool       `json:"must_change_password"`
	LastLoginAt        *time.Time `json:"last_login_at"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`

	// RolePermissions are the permissions of the user's role. They are not
	// part of the User JSON shape but are needed for authorization guards.
	RolePermissions []string `json:"-"`
}

// Me describes the current caller (GET /auth/me).
type Me struct {
	User             User       `json:"user"`
	Permissions      []string   `json:"permissions"`
	CSRFToken        string     `json:"csrf_token"`
	SessionExpiresAt *time.Time `json:"session_expires_at"`
	AuthMethod       string     `json:"auth_method"`
	MustSetup2FA     bool       `json:"must_setup_2fa"`
}

// Session is one of the caller's sessions (GET /auth/sessions).
type Session struct {
	ID         string    `json:"id"`
	IP         *string   `json:"ip"`
	UserAgent  string    `json:"user_agent"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	Current    bool      `json:"current"`
}

// LoginResponse is the body of POST /auth/login.
type LoginResponse struct {
	MFARequired bool `json:"mfa_required"`
	Me          *Me  `json:"me"`
}

// SetupStatus is the body of GET /setup/status.
type SetupStatus struct {
	NeedsSetup bool   `json:"needs_setup"`
	Version    string `json:"version"`
}

// TOTPSetupResponse is the body of POST /auth/2fa/setup.
type TOTPSetupResponse struct {
	Secret     string `json:"secret"`
	OTPAuthURL string `json:"otpauth_url"`
}

// RecoveryCodesResponse is the body of POST /auth/2fa/enable.
type RecoveryCodesResponse struct {
	RecoveryCodes []string `json:"recovery_codes"`
}
