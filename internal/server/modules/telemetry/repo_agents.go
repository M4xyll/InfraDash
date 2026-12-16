package telemetry

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// repository holds the module's SQL (no HTTP, no business rules).
type repository struct {
	db *pgxpool.Pool
}

var agentSelect = `
	SELECT ag.id, a.id, a.kind, a.name, a.status, ag.status, ` + db.AgentOnlineSQL("ag") + `,
	       ag.version, ag.protocol_version, ag.os, ag.arch, ag.hostname, ag.capabilities,
	       ag.report_interval_seconds, ag.collect_docker, ag.collect_proxmox,
	       ag.last_seen_at, host(ag.last_ip), ag.last_inventory_at, ag.created_at, ag.updated_at
	  FROM agents ag
	  JOIN assets a ON a.id = ag.asset_id`

func scanAgent(row pgx.Row) (Agent, error) {
	var ag Agent
	err := row.Scan(&ag.ID, &ag.Asset.ID, &ag.Asset.Kind, &ag.Asset.Name, &ag.Asset.Status, &ag.Status, &ag.Online,
		&ag.Version, &ag.ProtocolVersion, &ag.OS, &ag.Arch, &ag.Hostname, &ag.Capabilities,
		&ag.ReportIntervalSeconds, &ag.CollectDocker, &ag.CollectProxmox,
		&ag.LastSeenAt, &ag.LastIP, &ag.LastInventoryAt, &ag.CreatedAt, &ag.UpdatedAt)
	if err != nil {
		return Agent{}, err
	}
	if ag.Capabilities == nil {
		ag.Capabilities = []string{}
	}
	ag.LastSeenAt, ag.LastInventoryAt = utcPtr(ag.LastSeenAt), utcPtr(ag.LastInventoryAt)
	ag.CreatedAt, ag.UpdatedAt = ag.CreatedAt.UTC(), ag.UpdatedAt.UTC()
	return ag, nil
}

// agentWhere builds the WHERE clause of GET /agents with positional
// parameters only.
func agentWhere(f agentFilter) (string, []any) {
	var conds []string
	var args []any
	// add appends arg and returns its placeholder.
	add := func(arg any) string {
		args = append(args, arg)
		return "$" + strconv.Itoa(len(args))
	}
	if f.Status != "" {
		conds = append(conds, "ag.status = "+add(f.Status))
	}
	if f.Online != nil {
		conds = append(conds, "("+db.AgentOnlineSQL("ag")+") = "+add(*f.Online))
	}
	if f.Q != "" {
		p := add(likePattern(f.Q))
		conds = append(conds, fmt.Sprintf(`(a.name ILIKE %[1]s ESCAPE '\' OR ag.hostname ILIKE %[1]s ESCAPE '\'
			OR ag.version ILIKE %[1]s ESCAPE '\' OR host(ag.last_ip) ILIKE %[1]s ESCAPE '\'
			OR ag.id::text ILIKE %[1]s ESCAPE '\')`, p))
	}
	if len(conds) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func (r *repository) listAgents(ctx context.Context, f agentFilter, p httpx.Page) ([]Agent, int, error) {
	where, args := agentWhere(f)
	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM agents ag JOIN assets a ON a.id = ag.asset_id`+where, args...).
		Scan(&total); err != nil {
		return nil, 0, err
	}
	n := len(args)
	args = append(args, p.Limit, p.Offset)
	rows, err := r.db.Query(ctx, agentSelect+where+
		` ORDER BY lower(a.name), ag.id LIMIT $`+strconv.Itoa(n+1)+` OFFSET $`+strconv.Itoa(n+2), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Agent{}
	for rows.Next() {
		ag, err := scanAgent(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, ag)
	}
	return out, total, rows.Err()
}

func getAgent(ctx context.Context, q db.Querier, id string) (Agent, error) {
	ag, err := scanAgent(q.QueryRow(ctx, agentSelect+` WHERE ag.id = $1`, id))
	if db.IsNoRows(err) {
		return Agent{}, httpx.NotFound("Agent")
	}
	return ag, err
}

// lockAgent returns the agent row locked for update.
func lockAgent(ctx context.Context, tx pgx.Tx, id string) (Agent, error) {
	ag, err := scanAgent(tx.QueryRow(ctx, agentSelect+` WHERE ag.id = $1 FOR UPDATE OF ag`, id))
	if db.IsNoRows(err) {
		return Agent{}, httpx.NotFound("Agent")
	}
	return ag, err
}

func updateAgentConfig(ctx context.Context, tx pgx.Tx, id string, interval int, docker, proxmox bool) error {
	_, err := tx.Exec(ctx, `
		UPDATE agents SET report_interval_seconds = $2, collect_docker = $3, collect_proxmox = $4, updated_at = now()
		 WHERE id = $1`, id, interval, docker, proxmox)
	return err
}

// revokeAgent marks an agent revoked; false when it already was.
func (r *repository) revokeAgent(ctx context.Context, id string) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE agents SET status = 'revoked', updated_at = now() WHERE id = $1 AND status <> 'revoked'`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// deleteAgent removes an agent (the asset is kept); false when absent.
func (r *repository) deleteAgent(ctx context.Context, id string) (bool, error) {
	tag, err := r.db.Exec(ctx, `DELETE FROM agents WHERE id = $1`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// agentConn is the connection state of an agent for the watcher.
type agentConn struct {
	AgentID string
	AssetID string
	Online  bool
}

// agentConnections returns the online state of every agent.
func (r *repository) agentConnections(ctx context.Context) ([]agentConn, error) {
	rows, err := r.db.Query(ctx, `SELECT ag.id, ag.asset_id, `+db.AgentOnlineSQL("ag")+` FROM agents ag`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []agentConn
	for rows.Next() {
		var c agentConn
		if err := rows.Scan(&c.AgentID, &c.AssetID, &c.Online); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// likePattern escapes LIKE wildcards in a user search and wraps it in %.
func likePattern(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(q) + "%"
}
