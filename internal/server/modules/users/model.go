package users

import (
	"time"

	"github.com/infradash/infradash/internal/server/auth"
)

// User is the API user shape, shared with the auth package (GET /auth/me).
type User = auth.User

// Role is a named permission set (docs/api.md §2).
type Role struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Permissions []string  `json:"permissions"`
	IsSystem    bool      `json:"is_system"`
	UserCount   int       `json:"user_count"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// TokenOwner is the owner reference embedded in APIToken.
type TokenOwner struct {
	ID       string `json:"id"`
	Username string `json:"username"`
}

// APIToken describes an API or kiosk token; the secret is never returned
// after creation.
type APIToken struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Kind        string     `json:"kind"`
	TokenPrefix string     `json:"token_prefix"`
	Permissions []string   `json:"permissions"`
	User        TokenOwner `json:"user"`
	ExpiresAt   *time.Time `json:"expires_at"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	LastUsedIP  *string    `json:"last_used_ip"`
	RevokedAt   *time.Time `json:"revoked_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

// CreatedToken is the response of POST /tokens: the only time the secret is
// visible.
type CreatedToken struct {
	Token    APIToken `json:"token"`
	Secret   string   `json:"secret"`
	KioskURL *string  `json:"kiosk_url"`
}

// createUserRequest is the body of POST /users.
type createUserRequest struct {
	Email              string `json:"email"`
	Username           string `json:"username"`
	DisplayName        string `json:"display_name"`
	Password           string `json:"password"`
	RoleID             string `json:"role_id"`
	MustChangePassword bool   `json:"must_change_password"`
}

// updateUserRequest is the body of PATCH /users/{id} (nil = unchanged).
type updateUserRequest struct {
	Email       *string `json:"email"`
	Username    *string `json:"username"`
	DisplayName *string `json:"display_name"`
	RoleID      *string `json:"role_id"`
	IsActive    *bool   `json:"is_active"`
	Locale      *string `json:"locale"`
}

// resetPasswordRequest is the body of POST /users/{id}/reset-password.
type resetPasswordRequest struct {
	NewPassword        string `json:"new_password"`
	MustChangePassword bool   `json:"must_change_password"`
}

// roleRequest is the body of POST /roles and PATCH /roles/{id}.
type roleRequest struct {
	Name        *string   `json:"name"`
	Description *string   `json:"description"`
	Permissions *[]string `json:"permissions"`
}

// createTokenRequest is the body of POST /tokens.
type createTokenRequest struct {
	Name          string   `json:"name"`
	Kind          string   `json:"kind"`
	Permissions   []string `json:"permissions"`
	ExpiresInDays *int     `json:"expires_in_days"`
}
