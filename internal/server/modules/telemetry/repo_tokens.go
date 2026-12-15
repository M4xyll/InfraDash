package telemetry

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/apitypes"
	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

const tokenSelect = `
	SELECT t.id, t.name, t.token_prefix, t.asset_kind,
	       a.id, a.kind, a.name, a.status,
	       p.id, p.kind, p.name, p.status,
	       l.id, l.name,
	       t.max_uses, t.use_count, t.expires_at, t.revoked_at, t.created_at
	  FROM agent_enrollment_tokens t
	  LEFT JOIN assets a ON a.id = t.asset_id
	  LEFT JOIN assets p ON p.id = t.parent_asset_id
	  LEFT JOIN locations l ON l.id = t.location_id`

// nullableRef collects the columns of a LEFT JOINed asset.
type nullableRef struct {
	id, kind, name, status *string
}

func (n nullableRef) ref() *apitypes.AssetRef {
	if n.id == nil {
		return nil
	}
	return &apitypes.AssetRef{ID: *n.id, Kind: deref(n.kind), Name: deref(n.name), Status: deref(n.status)}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func scanToken(row pgx.Row, now time.Time) (EnrollmentToken, error) {
	var t EnrollmentToken
	var asset, parent nullableRef
	var locID, locName *string
	err := row.Scan(&t.ID, &t.Name, &t.TokenPrefix, &t.AssetKind,
		&asset.id, &asset.kind, &asset.name, &asset.status,
		&parent.id, &parent.kind, &parent.name, &parent.status,
		&locID, &locName,
		&t.MaxUses, &t.UseCount, &t.ExpiresAt, &t.RevokedAt, &t.CreatedAt)
	if err != nil {
		return EnrollmentToken{}, err
	}
	t.Asset, t.ParentAsset = asset.ref(), parent.ref()
	if locID != nil {
		t.Location = &apitypes.NamedRef{ID: *locID, Name: deref(locName)}
	}
	t.ExpiresAt, t.CreatedAt, t.RevokedAt = t.ExpiresAt.UTC(), t.CreatedAt.UTC(), utcPtr(t.RevokedAt)
	t.State = tokenState(t.RevokedAt, t.UseCount, t.MaxUses, t.ExpiresAt, now)
	return t, nil
}

// listTokens returns enrollment tokens, newest first; inactive ones (revoked,
// expired, exhausted) only when includeInactive.
func (r *repository) listTokens(ctx context.Context, includeInactive bool, now time.Time) ([]EnrollmentToken, error) {
	query := tokenSelect + ` ORDER BY t.created_at DESC, t.id LIMIT $1`
	args := []any{maxListedTokens}
	if !includeInactive {
		query = tokenSelect + ` WHERE t.revoked_at IS NULL AND t.use_count < t.max_uses AND t.expires_at > $2
			ORDER BY t.created_at DESC, t.id LIMIT $1`
		args = append(args, now)
	}
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EnrollmentToken{}
	for rows.Next() {
		t, err := scanToken(rows, now)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *repository) getToken(ctx context.Context, id string, now time.Time) (EnrollmentToken, error) {
	t, err := scanToken(r.db.QueryRow(ctx, tokenSelect+` WHERE t.id = $1`, id), now)
	if db.IsNoRows(err) {
		return EnrollmentToken{}, httpx.NotFound("Enrollment token")
	}
	return t, err
}

// newTokenRow is an enrollment token to insert; Hash is SHA-256 of the secret.
type newTokenRow struct {
	Name          string
	Prefix        string
	Hash          []byte
	AssetID       *string
	AssetKind     string
	ParentAssetID *string
	LocationID    *string
	MaxUses       int
	ExpiresAt     time.Time
	CreatedBy     *string
}

func (r *repository) insertToken(ctx context.Context, t newTokenRow) (string, error) {
	var id string
	err := r.db.QueryRow(ctx, `
		INSERT INTO agent_enrollment_tokens
		       (name, token_prefix, token_hash, asset_id, asset_kind, parent_asset_id, location_id,
		        max_uses, expires_at, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id`,
		t.Name, t.Prefix, t.Hash, t.AssetID, t.AssetKind, t.ParentAssetID, t.LocationID,
		t.MaxUses, t.ExpiresAt, t.CreatedBy).Scan(&id)
	return id, err
}

// revokeToken marks a token revoked; false when it already was.
func (r *repository) revokeToken(ctx context.Context, id string) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE agent_enrollment_tokens SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// assetFacts is what token validation needs to know about an asset.
type assetFacts struct {
	Kind           string
	Name           string
	HasActiveAgent bool
}

// assetFacts returns facts about an asset, or found=false.
func (r *repository) assetFacts(ctx context.Context, id string) (assetFacts, bool, error) {
	var f assetFacts
	err := r.db.QueryRow(ctx, `
		SELECT a.kind, a.name,
		       EXISTS (SELECT 1 FROM agents ag WHERE ag.asset_id = a.id AND ag.status = 'active')
		  FROM assets a WHERE a.id = $1`, id).Scan(&f.Kind, &f.Name, &f.HasActiveAgent)
	if db.IsNoRows(err) {
		return f, false, nil
	}
	return f, err == nil, err
}

func (r *repository) locationExists(ctx context.Context, id string) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM locations WHERE id = $1)`, id).Scan(&ok)
	return ok, err
}
