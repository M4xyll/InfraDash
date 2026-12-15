package auditlog

import (
	"encoding/json"
	"time"
)

// Entry is one audit record (docs/api.md §2 AuditEntry).
type Entry struct {
	ID         int64           `json:"id"`
	OccurredAt time.Time       `json:"occurred_at"`
	ActorType  string          `json:"actor_type"`
	ActorID    string          `json:"actor_id"`
	ActorLabel string          `json:"actor_label"`
	Action     string          `json:"action"`
	TargetType string          `json:"target_type"`
	TargetID   string          `json:"target_id"`
	IP         *string         `json:"ip"`
	Success    bool            `json:"success"`
	Metadata   json.RawMessage `json:"metadata"`
}
