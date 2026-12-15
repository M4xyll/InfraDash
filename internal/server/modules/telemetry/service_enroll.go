package telemetry

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/secrets"
	"github.com/infradash/infradash/pkg/protocol"
)

// errInvalidEnrollToken is the single answer for unknown, revoked, expired
// and exhausted tokens, so the response never reveals which tokens exist.
var errInvalidEnrollToken = httpx.NewError(http.StatusUnauthorized, httpx.CodeInvalidToken,
	"Invalid, expired or already used enrollment token")

var errAssetHasAgent = httpx.Conflict("This asset already has an active agent: revoke it before enrolling a new one")

// maxAssetNameLen mirrors the inventory rule on asset names.
const maxAssetNameLen = 128

// How the target asset of an enrollment was found (audit metadata).
const (
	linkToken    = "token"
	linkMAC      = "mac"
	linkHostname = "hostname"
	linkNode     = "proxmox_node"
	linkCreated  = "created"
)

// enrollInput is a validated EnrollRequest.
type enrollInput struct {
	TokenHash    []byte
	Name         string
	Hostname     string
	Version      string
	Protocol     int
	OS           string
	Arch         string
	MachineID    string
	Platform     string
	Virtual      string
	CPUModel     string
	CPUThreads   int
	MemoryTotal  uint64
	MACs         []string
	Capabilities []string
}

// enrollResult is what the enrollment transaction produced.
type enrollResult struct {
	TokenID         string
	Asset           enrollAsset
	Link            string
	ReplacedAgentID string
	Agent           insertedAgent
	Secret          string
}

// protocolSupported reports whether a protocol version is accepted.
func protocolSupported(v int) bool {
	return v >= protocol.MinSupportedVersion && v <= protocol.Version
}

func errUnsupportedProtocol() error {
	return httpx.NewError(http.StatusUpgradeRequired, httpx.CodeUnsupportedProtocol,
		"Unsupported agent protocol version: upgrade the agent or the server")
}

// validTokenFormat checks "<prefix>" + 40 base62 characters before any
// database work.
func validTokenFormat(token, prefix string) bool {
	if len(token) != len(prefix)+40 || !strings.HasPrefix(token, prefix) {
		return false
	}
	for _, c := range token[len(prefix):] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return true
}

// enrollInputFrom validates and normalises an enrollment request.
func enrollInputFrom(req *protocol.EnrollRequest) (enrollInput, error) {
	if !protocolSupported(req.ProtocolVersion) {
		return enrollInput{}, errUnsupportedProtocol()
	}
	token := strings.TrimSpace(req.Token)
	if !validTokenFormat(token, protocol.EnrollmentTokenPrefix) {
		return enrollInput{}, errInvalidEnrollToken
	}
	in := enrollInput{
		TokenHash:    secrets.HashToken(token),
		Hostname:     cleanText(req.Host.Hostname, maxHostFieldLen),
		Version:      cleanText(req.AgentVersion, maxVersionLen),
		Protocol:     req.ProtocolVersion,
		OS:           cleanText(req.Host.OS, 32),
		Arch:         cleanText(req.Host.Arch, 32),
		MachineID:    cleanText(req.Host.MachineID, 64),
		Platform:     cleanText(strings.TrimSpace(req.Host.Platform+" "+req.Host.PlatformVersion), maxHostFieldLen),
		Virtual:      strings.ToLower(cleanText(req.Host.Virtualization, 32)),
		CPUModel:     cleanText(req.Host.CPUModel, maxHostFieldLen),
		CPUThreads:   req.Host.CPUThreads,
		MemoryTotal:  req.Host.MemoryTotal,
		MACs:         normalizeMACs(req.MACAddresses),
		Capabilities: cleanCapabilities(req.Capabilities),
	}
	if in.Capabilities == nil {
		in.Capabilities = []string{}
	}
	in.Name = cleanText(req.Name, maxAssetNameLen)
	if in.Name == "" {
		in.Name = cleanText(in.Hostname, maxAssetNameLen)
	}
	if in.Name == "" {
		return enrollInput{}, httpx.FieldError("name", "is required when the host reports no hostname")
	}
	return in, nil
}

// enroll exchanges an enrollment token for a new agent secret
// (agent-protocol.md §2), in one transaction.
func (m *Module) enroll(ctx context.Context, req *protocol.EnrollRequest) (*protocol.EnrollResponse, error) {
	in, err := enrollInputFrom(req)
	if err != nil {
		if errors.Is(err, errInvalidEnrollToken) {
			m.auditEnrollFailure(ctx, "invalid_token", "")
		}
		return nil, err
	}
	now := m.now().UTC()
	var res enrollResult
	err = db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		res = enrollResult{}
		return m.enrollTx(ctx, tx, &in, &res, now)
	})
	if err != nil {
		switch {
		case errors.Is(err, errInvalidEnrollToken):
			m.auditEnrollFailure(ctx, "invalid_token", "")
		case errors.Is(err, errAssetHasAgent):
			m.auditEnrollFailure(ctx, "asset_has_active_agent", res.Asset.ID)
		}
		return nil, err
	}

	meta := map[string]any{
		"asset_id": res.Asset.ID, "asset_name": res.Asset.Name, "link": res.Link,
		"enrollment_token_id": res.TokenID, "agent_version": in.Version, "hostname": in.Hostname,
	}
	if res.ReplacedAgentID != "" {
		meta["replaced_agent_id"] = res.ReplacedAgentID
	}
	m.audit.Log(ctx, audit.Entry{
		Action: "agent.enroll", TargetType: "agent", TargetID: res.Agent.ID, Metadata: meta,
		Actor: &audit.Actor{Type: "agent", ID: res.Agent.ID, Label: in.Name},
	})
	evt := events.AssetUpdated
	if res.Link == linkCreated {
		evt = events.AssetCreated
	}
	m.bus.Publish(evt, events.InventoryChangedData{AssetID: res.Asset.ID, Kind: res.Asset.Kind})

	return &protocol.EnrollResponse{
		AgentID:    res.Agent.ID,
		AgentToken: res.Secret,
		AssetID:    res.Asset.ID,
		AssetName:  res.Asset.Name,
		Config: protocol.AgentConfig{
			ReportIntervalSeconds:    res.Agent.ReportInterval,
			InventoryIntervalSeconds: protocol.DefaultInventorySecs,
			CollectDocker:            res.Agent.CollectDocker,
			CollectProxmox:           res.Agent.CollectProxmox,
		},
	}, nil
}

func (m *Module) enrollTx(ctx context.Context, tx pgx.Tx, in *enrollInput, res *enrollResult, now time.Time) error {
	tok, found, err := lockEnrollmentToken(ctx, tx, in.TokenHash)
	if err != nil {
		return err
	}
	if !found || tokenState(tok.RevokedAt, tok.UseCount, tok.MaxUses, tok.ExpiresAt, now) != tokenActive {
		return errInvalidEnrollToken
	}
	res.TokenID = tok.ID

	if res.Asset, res.Link, err = resolveEnrollTarget(ctx, tx, &tok, in); err != nil {
		return err
	}
	existing, found, err := lockAssetAgent(ctx, tx, res.Asset.ID)
	if err != nil {
		return err
	}
	if found {
		if existing.Status == agentActive {
			return errAssetHasAgent
		}
		// agents.asset_id is unique: a revoked agent is replaced.
		if err := deleteAgentTx(ctx, tx, existing.ID); err != nil {
			return err
		}
		res.ReplacedAgentID = existing.ID
	}

	if res.Secret, err = secrets.NewToken(protocol.AgentTokenPrefix); err != nil {
		return err
	}
	res.Agent, err = insertAgent(ctx, tx, newAgentRow{
		AssetID: res.Asset.ID, Prefix: secrets.TokenDisplayPrefix(res.Secret), Hash: secrets.HashToken(res.Secret),
		Version: in.Version, ProtocolVersion: in.Protocol, OS: in.OS, Arch: in.Arch, Hostname: in.Hostname,
		MachineID: in.MachineID, Capabilities: in.Capabilities, EnrolledVia: tok.ID,
	})
	if db.IsUniqueViolation(err) && db.ConstraintName(err) == "agents_asset_id_key" {
		return errAssetHasAgent
	}
	if err != nil {
		return err
	}
	return incrementTokenUse(ctx, tx, tok.ID)
}

// resolveEnrollTarget finds the asset of a new agent: the token-bound asset,
// else a unique discovered VM matching a MAC address, else a unique one
// matching the hostname, else (server tokens) a unique Proxmox node created
// by the agentless integration matching the hostname, else a new asset
// described by the token. The node step keeps agent and agentless modes from
// creating two assets for one node (architecture.md §1).
func resolveEnrollTarget(ctx context.Context, tx pgx.Tx, tok *enrollTokenRow, in *enrollInput) (enrollAsset, string, error) {
	if tok.AssetID != nil {
		a, ok, err := lockAsset(ctx, tx, *tok.AssetID)
		if err != nil {
			return a, "", err
		}
		if !ok { // unreachable: the token is deleted with its asset
			return a, "", errInvalidEnrollToken
		}
		return a, linkToken, nil
	}
	for _, step := range []struct {
		link string
		find func() ([]string, error)
	}{
		{linkMAC, func() ([]string, error) { return findVMsByMAC(ctx, tx, in.MACs) }},
		{linkHostname, func() ([]string, error) { return findVMsByHostname(ctx, tx, in.Hostname) }},
		{linkNode, func() ([]string, error) {
			if tok.AssetKind != "server" {
				return nil, nil
			}
			return findProxmoxNodesByHostname(ctx, tx, in.Hostname)
		}},
	} {
		ids, err := step.find()
		if err != nil {
			return enrollAsset{}, "", err
		}
		if len(ids) != 1 { // none, or ambiguous: never guess
			continue
		}
		a, ok, err := lockAsset(ctx, tx, ids[0])
		if err != nil {
			return a, "", err
		}
		if ok {
			return a, step.link, nil
		}
	}
	a, err := createEnrollAsset(ctx, tx, tok, in)
	return a, linkCreated, err
}

// createEnrollAsset creates the asset described by the token.
func createEnrollAsset(ctx context.Context, tx pgx.Tx, tok *enrollTokenRow, in *enrollInput) (enrollAsset, error) {
	row := newAssetRow{
		Kind: tok.AssetKind, LocationID: tok.LocationID, Name: in.Name, Hostname: in.Hostname,
		OS: in.Platform, CPUModel: in.CPUModel,
	}
	if tok.AssetKind == "vm" {
		if tok.ParentAssetID == nil {
			return enrollAsset{}, errOrphanVMToken
		}
		kind, err := assetKind(ctx, tx, *tok.ParentAssetID)
		if err != nil {
			return enrollAsset{}, err
		}
		if kind != "server" {
			return enrollAsset{}, errOrphanVMToken
		}
		row.ParentID = tok.ParentAssetID
		row.Subtype = "vm"
		if in.Virtual == "lxc" {
			row.Subtype = "lxc"
		}
	}
	if in.CPUThreads > 0 {
		n := in.CPUThreads
		row.CPUCores = &n
	}
	if in.MemoryTotal > 0 {
		mem := clampU64(in.MemoryTotal)
		row.Memory = &mem
	}
	id, err := insertAsset(ctx, tx, row)
	return enrollAsset{ID: id, Kind: row.Kind, Name: row.Name}, err
}

var errOrphanVMToken = httpx.NewError(http.StatusUnprocessableEntity, httpx.CodeValidation,
	"The enrollment token targets a VM whose parent server no longer exists")

// auditEnrollFailure records a rejected enrollment (never the token).
func (m *Module) auditEnrollFailure(ctx context.Context, reason, assetID string) {
	e := audit.Entry{Action: "agent.enroll", Failed: true, Metadata: map[string]any{"reason": reason},
		Actor: &audit.Actor{Type: "anonymous"}}
	if assetID != "" {
		e.TargetType, e.TargetID = "asset", assetID
	}
	m.audit.Log(ctx, e)
}
