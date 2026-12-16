package telemetry

import (
	"context"
	"strings"
	"time"

	"github.com/M4xyll/InfraDash/internal/server/audit"
	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
	"github.com/M4xyll/InfraDash/internal/server/identity"
	"github.com/M4xyll/InfraDash/internal/server/publicurl"
	"github.com/M4xyll/InfraDash/internal/server/secrets"
	"github.com/M4xyll/InfraDash/pkg/protocol"
)

// installCommands builds the one-liners of docs/api.md §6. serverURL must be
// shell-safe (publicurl.IsShellSafe) and secrets are base62.
//
// The token never appears in an argv: "--token X" would sit in the command
// line of sudo and bash (readable by every local user for the whole install)
// and in sudo's log, and "sudo --preserve-env=VAR" logs the value too
// (ENV=…). Instead a shell assignment is prepended to the script on stdin;
// echo is a builtin, so no process is started with the token either.
func installCommands(serverURL, secret string) InstallCommands {
	script := "curl -fsSL " + serverURL + protocol.PathInstall
	cmd := "(echo INFRADASH_ENROLL_TOKEN=" + secret + "; " + script + ") | sudo bash -s"
	return InstallCommands{
		Command:          cmd,
		PremiumCommand:   cmd + " -- --premium",
		UninstallCommand: script + " | sudo bash -s -- --uninstall",
	}
}

// optionalID normalises an optional UUID field ("" and null mean absent).
func optionalID(v *httpx.Validator, field string, p *string) *string {
	if p == nil || strings.TrimSpace(*p) == "" {
		return nil
	}
	id := strings.ToLower(strings.TrimSpace(*p))
	v.UUID(field, id, false)
	return &id
}

// validateTokenRequest checks a POST /agents/enrollment-tokens body,
// including the referenced rows, and returns the row to insert (without
// secret).
func (m *Module) validateTokenRequest(ctx context.Context, in *createTokenRequest) (newTokenRow, error) {
	v := httpx.NewValidator()
	row := newTokenRow{AssetKind: "server", MaxUses: defaultMaxUses}
	if in.Name != nil {
		row.Name = strings.TrimSpace(*in.Name)
		v.MaxLen("name", row.Name, maxTokenNameLen)
		v.NoControlChars("name", row.Name, false)
	}
	if in.AssetKind != nil {
		row.AssetKind = *in.AssetKind
		v.OneOf("asset_kind", row.AssetKind, "server", "vm")
	}
	if in.MaxUses != nil {
		row.MaxUses = *in.MaxUses
		v.IntBetween("max_uses", row.MaxUses, 1, maxMaxUses)
	}
	hours := defaultExpiresInHours
	if in.ExpiresInHours != nil {
		hours = *in.ExpiresInHours
		v.IntBetween("expires_in_hours", hours, 1, maxExpiresInHours)
	}
	row.ExpiresAt = m.now().UTC().Add(time.Duration(hours) * time.Hour)
	row.AssetID = optionalID(v, "asset_id", in.AssetID)
	row.ParentAssetID = optionalID(v, "parent_asset_id", in.ParentAssetID)
	row.LocationID = optionalID(v, "location_id", in.LocationID)
	switch {
	case row.AssetID != nil:
		// The asset already exists: kind, parent and location are its own.
		v.Check(row.ParentAssetID == nil, "parent_asset_id", "must be empty when asset_id is set")
		v.Check(row.LocationID == nil, "location_id", "must be empty when asset_id is set")
	case row.AssetKind == "vm":
		// Optional: a VM hosted at an external provider has no host server
		// inside InfraDash. When set it must reference a server (below).
	default:
		v.Check(row.ParentAssetID == nil, "parent_asset_id", "is only allowed when asset_kind is vm")
	}
	if err := v.Err(); err != nil {
		return row, err
	}

	if row.AssetID != nil {
		f, found, err := m.repo.assetFacts(ctx, *row.AssetID)
		switch {
		case err != nil:
			return row, err
		case !found || (f.Kind != "server" && f.Kind != "vm"):
			v.Add("asset_id", "must reference an existing server or VM")
		case f.HasActiveAgent:
			v.Add("asset_id", "already has an active agent")
		default:
			row.AssetKind = f.Kind
		}
	}
	if row.ParentAssetID != nil {
		f, found, err := m.repo.assetFacts(ctx, *row.ParentAssetID)
		if err != nil {
			return row, err
		}
		v.Check(found && f.Kind == "server", "parent_asset_id", "must reference an existing server")
	}
	if row.LocationID != nil {
		ok, err := m.repo.locationExists(ctx, *row.LocationID)
		if err != nil {
			return row, err
		}
		v.Check(ok, "location_id", "must reference an existing location")
	}
	return row, v.Err()
}

// createToken issues an enrollment token; the secret is returned once and
// only its hash is stored. serverURL comes from publicurl.Resolve.
func (m *Module) createToken(ctx context.Context, serverURL string, in *createTokenRequest) (CreatedEnrollmentToken, error) {
	if !publicurl.IsShellSafe(serverURL) {
		return CreatedEnrollmentToken{}, httpx.Conflict(
			"The server public URL cannot be determined safely: set instance.public_url in the settings")
	}
	row, err := m.validateTokenRequest(ctx, in)
	if err != nil {
		return CreatedEnrollmentToken{}, err
	}
	secret, err := secrets.NewToken(protocol.EnrollmentTokenPrefix)
	if err != nil {
		return CreatedEnrollmentToken{}, err
	}
	row.Prefix, row.Hash = secrets.TokenDisplayPrefix(secret), secrets.HashToken(secret)
	if p := identity.FromContext(ctx); p != nil && p.UserID != "" {
		row.CreatedBy = &p.UserID
	}
	id, err := m.repo.insertToken(ctx, row)
	if db.IsForeignKeyViolation(err) { // a referenced row was deleted meanwhile
		return CreatedEnrollmentToken{}, httpx.Validation(map[string]string{"asset_id": "a referenced asset or location no longer exists"})
	}
	if err != nil {
		return CreatedEnrollmentToken{}, err
	}
	tok, err := m.repo.getToken(ctx, id, m.now().UTC())
	if err != nil {
		return CreatedEnrollmentToken{}, err
	}
	m.audit.Log(ctx, audit.Entry{Action: "agent.enrollment_token.create", TargetType: "enrollment_token", TargetID: id,
		Metadata: map[string]any{
			"name": tok.Name, "asset_id": row.AssetID, "asset_kind": tok.AssetKind,
			"parent_asset_id": row.ParentAssetID, "location_id": row.LocationID,
			"max_uses": tok.MaxUses, "expires_at": tok.ExpiresAt,
		}})
	return CreatedEnrollmentToken{Token: tok, Secret: secret, Install: installCommands(serverURL, secret)}, nil
}

// revokeToken revokes an enrollment token; revoking twice is a no-op.
func (m *Module) revokeToken(ctx context.Context, id string) error {
	tok, err := m.repo.getToken(ctx, id, m.now().UTC())
	if err != nil {
		return err
	}
	revoked, err := m.repo.revokeToken(ctx, id)
	if err != nil {
		return err
	}
	if revoked {
		m.audit.Log(ctx, audit.Entry{Action: "agent.enrollment_token.revoke", TargetType: "enrollment_token", TargetID: id,
			Metadata: map[string]any{"name": tok.Name, "use_count": tok.UseCount}})
	}
	return nil
}
