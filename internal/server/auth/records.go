package auth

import "time"

// owner is the part of a user row needed to build a Principal. It is loaded
// together with the credential (session or token) in a single query.
type owner struct {
	UserID          string
	Username        string
	DisplayName     string
	IsActive        bool
	TOTPEnabled     bool
	RoleName        string
	RolePermissions []string
}

// sessionRecord is a session row joined with its owner.
type sessionRecord struct {
	ID         string
	CSRFToken  string
	MFAPending bool
	LastSeenAt time.Time
	ExpiresAt  time.Time
	Owner      owner
}

// tokenRecord is an API token row joined with its owner.
type tokenRecord struct {
	ID          string
	Kind        string
	Permissions []string
	ExpiresAt   *time.Time
	RevokedAt   *time.Time
	LastUsedAt  *time.Time
	Owner       owner
}

// credentials is what the login and 2FA flows need to know about a user.
type credentials struct {
	UserID        string
	Username      string
	Email         string
	PasswordHash  string
	IsActive      bool
	TOTPEnabled   bool
	TOTPSecretEnc []byte
	LockedUntil   *time.Time
}

// newSession describes a session to create.
type newSession struct {
	UserID     string
	MFAPending bool
	IP         string
	UserAgent  string
	ExpiresAt  time.Time
}

// issuedSession is a freshly created session. Token is the only copy of the
// secret cookie value: it is never stored.
type issuedSession struct {
	ID        string
	Token     string
	CSRFToken string
	ExpiresAt time.Time
}
