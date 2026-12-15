package telemetry

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/db"
)

// enrollTokenRow is an enrollment token loaded (and locked) during enrollment.
type enrollTokenRow struct {
	ID            string
	AssetID       *string
	AssetKind     string
	ParentAssetID *string
	LocationID    *string
	MaxUses       int
	UseCount      int
	ExpiresAt     time.Time
	RevokedAt     *time.Time
}

// lockEnrollmentToken loads a token by hash FOR UPDATE so concurrent
// enrollments with the same token are serialised (use_count is re-read after
// the lock is granted).
func lockEnrollmentToken(ctx context.Context, tx pgx.Tx, hash []byte) (enrollTokenRow, bool, error) {
	var t enrollTokenRow
	err := tx.QueryRow(ctx, `
		SELECT id, asset_id, asset_kind, parent_asset_id, location_id, max_uses, use_count, expires_at, revoked_at
		  FROM agent_enrollment_tokens WHERE token_hash = $1 FOR UPDATE`, hash).
		Scan(&t.ID, &t.AssetID, &t.AssetKind, &t.ParentAssetID, &t.LocationID, &t.MaxUses, &t.UseCount,
			&t.ExpiresAt, &t.RevokedAt)
	if db.IsNoRows(err) {
		return t, false, nil
	}
	return t, err == nil, err
}

func incrementTokenUse(ctx context.Context, tx pgx.Tx, id string) error {
	_, err := tx.Exec(ctx, `UPDATE agent_enrollment_tokens SET use_count = use_count + 1 WHERE id = $1`, id)
	return err
}

// enrollAsset is the asset an agent enrolls into.
type enrollAsset struct {
	ID   string
	Kind string
	Name string
}

// lockAsset loads an asset FOR UPDATE: it serialises concurrent enrollments
// into the same asset so the active-agent check below cannot race.
func lockAsset(ctx context.Context, tx pgx.Tx, id string) (enrollAsset, bool, error) {
	a := enrollAsset{ID: id}
	err := tx.QueryRow(ctx, `SELECT kind, name FROM assets WHERE id = $1 FOR UPDATE`, id).Scan(&a.Kind, &a.Name)
	if db.IsNoRows(err) {
		return a, false, nil
	}
	return a, err == nil, err
}

// assetKind returns the kind of an asset ("" when absent).
func assetKind(ctx context.Context, tx pgx.Tx, id string) (string, error) {
	var kind string
	err := tx.QueryRow(ctx, `SELECT kind FROM assets WHERE id = $1`, id).Scan(&kind)
	if db.IsNoRows(err) {
		return "", nil
	}
	return kind, err
}

// linkableVMs is the candidate set of the enrollment auto-link: VMs
// discovered through Proxmox that have no active agent yet.
const linkableVMs = `
	SELECT a.id FROM assets a
	 WHERE a.kind = 'vm' AND a.source = 'proxmox'
	   AND NOT EXISTS (SELECT 1 FROM agents ag WHERE ag.asset_id = a.id AND ag.status = 'active')`

// findVMsByMAC returns up to two linkable VMs with one of macs (lower-case).
// Guest MACs may be recorded as interfaces of the VM or on its IP addresses,
// both are looked at.
func findVMsByMAC(ctx context.Context, tx pgx.Tx, macs []string) ([]string, error) {
	if len(macs) == 0 {
		return nil, nil
	}
	return collectIDs(tx.Query(ctx, linkableVMs+`
	   AND (EXISTS (SELECT 1 FROM asset_interfaces i WHERE i.asset_id = a.id AND lower(i.mac) = ANY($1))
	        OR EXISTS (SELECT 1 FROM ip_addresses ip WHERE ip.asset_id = a.id AND lower(ip.mac) = ANY($1)))
	 ORDER BY a.id LIMIT 2`, macs))
}

// findVMsByHostname returns up to two linkable VMs named (or with the
// hostname) host, case-insensitively.
func findVMsByHostname(ctx context.Context, tx pgx.Tx, host string) ([]string, error) {
	if host == "" {
		return nil, nil
	}
	return collectIDs(tx.Query(ctx, linkableVMs+`
	   AND (lower(a.name) = lower($1) OR lower(a.hostname) = lower($1))
	 ORDER BY a.id LIMIT 2`, host))
}

// findProxmoxNodesByHostname returns up to two servers created by the
// agentless Proxmox integration (discovery.EnsureProxmoxNode) without an
// active agent, named (or with the hostname) host, case-insensitively. A
// Proxmox node's name is its hostname.
func findProxmoxNodesByHostname(ctx context.Context, tx pgx.Tx, host string) ([]string, error) {
	if host == "" {
		return nil, nil
	}
	return collectIDs(tx.Query(ctx, `
	SELECT a.id FROM assets a
	 WHERE a.kind = 'server' AND a.source = 'proxmox'
	   AND NOT EXISTS (SELECT 1 FROM agents ag WHERE ag.asset_id = a.id AND ag.status = 'active')
	   AND (lower(a.name) = lower($1) OR lower(a.hostname) = lower($1))
	 ORDER BY a.id LIMIT 2`, host))
}

func collectIDs(rows pgx.Rows, err error) ([]string, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// newAssetRow is an asset created by enrollment (source='agent').
type newAssetRow struct {
	Kind       string
	Subtype    string
	ParentID   *string
	LocationID *string
	Name       string
	Hostname   string
	OS         string
	CPUModel   string
	CPUCores   *int
	Memory     *int64
}

// insertAsset creates the asset of a new agent. VMs without an explicit
// location inherit their parent's, like assets created in the UI.
func insertAsset(ctx context.Context, tx pgx.Tx, a newAssetRow) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `
		INSERT INTO assets (kind, subtype, parent_id, location_id, name, hostname, os, cpu_model, cpu_cores,
		                    memory_bytes, source)
		VALUES ($1, $2, $3::uuid,
		        COALESCE($4::uuid, (SELECT p.location_id FROM assets p WHERE p.id = $3::uuid)),
		        $5, $6, $7, $8, $9, $10, 'agent')
		RETURNING id`,
		a.Kind, a.Subtype, a.ParentID, a.LocationID, a.Name, a.Hostname, a.OS, a.CPUModel, a.CPUCores, a.Memory).
		Scan(&id)
	return id, err
}

// existingAgent is the agent row already attached to an asset.
type existingAgent struct {
	ID     string
	Status string
}

func lockAssetAgent(ctx context.Context, tx pgx.Tx, assetID string) (existingAgent, bool, error) {
	var a existingAgent
	err := tx.QueryRow(ctx, `SELECT id, status FROM agents WHERE asset_id = $1 FOR UPDATE`, assetID).
		Scan(&a.ID, &a.Status)
	if db.IsNoRows(err) {
		return a, false, nil
	}
	return a, err == nil, err
}

func deleteAgentTx(ctx context.Context, tx pgx.Tx, id string) error {
	_, err := tx.Exec(ctx, `DELETE FROM agents WHERE id = $1`, id)
	return err
}

// newAgentRow is an agent created by enrollment; Hash is SHA-256 of the secret.
type newAgentRow struct {
	AssetID         string
	Prefix          string
	Hash            []byte
	Version         string
	ProtocolVersion int
	OS              string
	Arch            string
	Hostname        string
	MachineID       string
	Capabilities    []string
	EnrolledVia     string
}

// insertedAgent carries the defaults the database assigned to a new agent.
type insertedAgent struct {
	ID             string
	ReportInterval int
	CollectDocker  bool
	CollectProxmox bool
}

func insertAgent(ctx context.Context, tx pgx.Tx, a newAgentRow) (insertedAgent, error) {
	var out insertedAgent
	err := tx.QueryRow(ctx, `
		INSERT INTO agents (asset_id, token_prefix, token_hash, version, protocol_version, os, arch, hostname,
		                    machine_id, capabilities, enrolled_via)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id, report_interval_seconds, collect_docker, collect_proxmox`,
		a.AssetID, a.Prefix, a.Hash, a.Version, a.ProtocolVersion, a.OS, a.Arch, a.Hostname,
		a.MachineID, a.Capabilities, a.EnrolledVia).
		Scan(&out.ID, &out.ReportInterval, &out.CollectDocker, &out.CollectProxmox)
	return out, err
}
