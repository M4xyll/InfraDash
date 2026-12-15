package auth

import (
	"context"
	"errors"
	"time"

	"github.com/infradash/infradash/internal/server/audit"
)

// errNotFound is returned by stores when no row matches.
var errNotFound = errors.New("auth: not found")

// credentialStore is what Authenticate needs on every request. It is kept
// small so the middleware can be unit tested with an in-memory fake.
type credentialStore interface {
	// lookupSession returns the session whose token hashes to tokenHash,
	// joined with its owner, or errNotFound.
	lookupSession(ctx context.Context, tokenHash []byte) (*sessionRecord, error)
	// touchSession sets last_seen_at (callers throttle to once per minute).
	touchSession(ctx context.Context, sessionID string, at time.Time) error
	// lookupAPIToken returns the API token hashing to tokenHash, joined with
	// its owner, or errNotFound.
	lookupAPIToken(ctx context.Context, tokenHash []byte) (*tokenRecord, error)
	// touchAPIToken records last use (callers throttle to once per minute).
	touchAPIToken(ctx context.Context, tokenID, ip string, at time.Time) error
}

// settingsStore is the subset of *settings.Store used by this package.
type settingsStore interface {
	Int(key string) int64
	Bool(key string) bool
	String(key string) string
	Set(ctx context.Context, key string, value any) error
}

// auditLogger is the subset of *audit.Logger used by this package.
type auditLogger interface {
	Log(ctx context.Context, e audit.Entry)
}
