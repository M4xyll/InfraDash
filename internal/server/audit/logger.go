// Package audit records security-relevant actions in audit_logs. Logging never
// fails the caller's request: errors are reported through slog only.
package audit

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

// Actor overrides the actor derived from the request context (agents, system jobs,
// anonymous login attempts).
type Actor struct {
	Type  string // user | api_token | agent | system | anonymous
	ID    string
	Label string
}

// System is the actor for background jobs.
var System = &Actor{Type: "system", Label: "system"}

// Entry is one audit record.
type Entry struct {
	Action     string // "<resource>.<verb>", e.g. "asset.create", "auth.login"
	TargetType string // "asset", "user", ...
	TargetID   string
	Failed     bool           // true for denied/failed attempts
	Metadata   map[string]any // never put secrets here
	Actor      *Actor         // optional override
}

// Logger writes audit entries.
type Logger struct {
	db  *pgxpool.Pool
	log *slog.Logger
}

// NewLogger creates an audit logger.
func NewLogger(db *pgxpool.Pool, log *slog.Logger) *Logger {
	return &Logger{db: db, log: log}
}

// Log writes an entry. The actor is taken from e.Actor or from the Principal in
// ctx; the IP from the client IP stored in ctx.
func (l *Logger) Log(ctx context.Context, e Entry) {
	actorType, actorID, actorLabel := "anonymous", "", ""
	if e.Actor != nil {
		actorType, actorID, actorLabel = e.Actor.Type, e.Actor.ID, e.Actor.Label
	} else if p := identity.FromContext(ctx); p != nil {
		actorType, actorID, actorLabel = p.ActorType(), p.ActorID(), p.ActorLabel()
	}

	var ip *string
	if s := httpx.ClientIPString(ctx); s != "" {
		ip = &s
	}
	meta := e.Metadata
	if meta == nil {
		meta = map[string]any{}
	}
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		metaJSON = []byte(`{}`)
	}

	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, err = l.db.Exec(wctx, `
		INSERT INTO audit_logs (actor_type, actor_id, actor_label, action, target_type, target_id, ip, success, metadata)
		VALUES ($1, $2, $3, $4, $5, $6, $7::inet, $8, $9)`,
		actorType, actorID, actorLabel, e.Action, e.TargetType, e.TargetID, ip, !e.Failed, metaJSON)
	if err != nil {
		l.log.Error("audit: write failed", "action", e.Action, "err", err)
	}
}
