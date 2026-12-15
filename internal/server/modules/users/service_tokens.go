package users

import (
	"context"
	"time"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/auth"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
	"github.com/infradash/infradash/internal/server/secrets"
)

// kioskURLPrefix is the SPA route of the TV view; the token travels in the
// fragment so it never reaches server logs or Referer headers.
const kioskURLPrefix = "/tv#token="

// listTokens returns the tokens of userID ("" = the caller).
func (m *Module) listTokens(ctx context.Context, caller *identity.Principal, userID string) ([]APIToken, error) {
	if userID == "" {
		userID = caller.UserID
	}
	if userID != caller.UserID && !caller.Has(identity.PermUsersRead) {
		return nil, httpx.Forbidden("")
	}
	return m.repo.listTokens(ctx, userID)
}

// createToken issues a token for the caller. Its permissions must be a subset
// of the caller's; the secret is returned once and only its hash is stored.
func (m *Module) createToken(ctx context.Context, caller *identity.Principal, in *createTokenRequest) (CreatedToken, error) {
	perms, err := in.validate()
	if err != nil {
		return CreatedToken{}, err
	}
	if !canGrant(caller, perms) {
		return CreatedToken{}, errExceedsPrivileges()
	}
	secret, err := secrets.NewToken(auth.APITokenPrefix)
	if err != nil {
		return CreatedToken{}, err
	}
	var expires *time.Time
	if in.ExpiresInDays != nil {
		t := m.now().Add(time.Duration(*in.ExpiresInDays) * 24 * time.Hour).UTC()
		expires = &t
	}
	id, err := m.repo.insertToken(ctx, newTokenRow{
		UserID:      caller.UserID,
		Name:        in.Name,
		Kind:        in.Kind,
		Prefix:      secrets.TokenDisplayPrefix(secret),
		Hash:        secrets.HashToken(secret),
		Permissions: perms,
		ExpiresAt:   expires,
	})
	if err != nil {
		return CreatedToken{}, err
	}
	tok, err := getToken(ctx, m.pool, id)
	if err != nil {
		return CreatedToken{}, err
	}
	out := CreatedToken{Token: tok, Secret: secret}
	if in.Kind == auth.TokenKindKiosk {
		u := kioskURLPrefix + secret
		out.KioskURL = &u
	}
	m.audit.Log(ctx, audit.Entry{Action: "token.create", TargetType: "api_token", TargetID: id,
		Metadata: map[string]any{"name": in.Name, "kind": in.Kind, "permissions": perms, "expires_at": expires}})
	return out, nil
}

// revokeToken revokes a token owned by the caller, or any token with
// users:write. Tokens of other users are reported as missing otherwise.
func (m *Module) revokeToken(ctx context.Context, caller *identity.Principal, id string) error {
	tok, err := getToken(ctx, m.pool, id)
	if err != nil {
		return err
	}
	if tok.User.ID != caller.UserID && !caller.Has(identity.PermUsersWrite) {
		return httpx.NotFound("Token")
	}
	revoked, err := m.repo.revokeToken(ctx, id)
	if err != nil {
		return err
	}
	if revoked {
		m.audit.Log(ctx, audit.Entry{Action: "token.revoke", TargetType: "api_token", TargetID: id,
			Metadata: map[string]any{"name": tok.Name, "kind": tok.Kind, "owner_id": tok.User.ID}})
	}
	return nil
}
