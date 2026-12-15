package integrations

import (
	"time"

	"github.com/infradash/infradash/internal/server/apitypes"
)

// Integration statuses (integrations.status).
const (
	statusPending  = "pending"
	statusOK       = "ok"
	statusError    = "error"
	statusDisabled = "disabled"
)

// Bounds of sync_interval_seconds (schema CHECK) and its default.
const (
	minSyncInterval     = 15
	maxSyncInterval     = 86400
	defaultSyncInterval = 60
	maxNameLen          = 128
)

// Integration is the API representation (docs/api.md §8). Secret values are
// never part of it: only the names of the secrets that are set.
type Integration struct {
	ID                  string         `json:"id"`
	Type                string         `json:"type"`
	Name                string         `json:"name"`
	Config              map[string]any `json:"config"`
	SecretFieldsSet     []string       `json:"secret_fields_set"`
	Enabled             bool           `json:"enabled"`
	SyncIntervalSeconds int            `json:"sync_interval_seconds"`
	Status              string         `json:"status"`
	LastSyncAt          *time.Time     `json:"last_sync_at"`
	LastError           string         `json:"last_error"`
	WebhookURL          *string        `json:"webhook_url"`
	CreatedAt           time.Time      `json:"created_at"`
	UpdatedAt           time.Time      `json:"updated_at"`
}

// createRequest is the body of POST /integrations.
type createRequest struct {
	Type                string            `json:"type"`
	Name                string            `json:"name"`
	Config              map[string]any    `json:"config"`
	Secrets             map[string]string `json:"secrets"`
	Enabled             *bool             `json:"enabled"`
	SyncIntervalSeconds *int              `json:"sync_interval_seconds"`
}

// updateRequest is the body of PATCH /integrations/{id}. Absent (or null)
// members are unchanged; config replaces the whole configuration; secrets
// follow the merge semantics of mergeSecrets, except that a config changing a
// credential target must carry every stored secret again (checkRetarget).
type updateRequest struct {
	Name                *string           `json:"name"`
	Config              map[string]any    `json:"config"`
	Secrets             map[string]string `json:"secrets"`
	Enabled             *bool             `json:"enabled"`
	SyncIntervalSeconds *int              `json:"sync_interval_seconds"`
}

// integrationRow is a row of the integrations table.
type integrationRow struct {
	ID                  string
	Type                string
	Name                string
	Config              map[string]any
	SecretEnc           []byte
	Enabled             bool
	SyncIntervalSeconds int
	Status              string
	LastSyncAt          *time.Time
	LastError           string
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// TestResult is the body of POST /integrations/{id}/test (docs/api.md §8).
// Unlike the shared apitypes.OKMessage, details is always present: null when
// the runner gave none (nullable fields are null, never omitted).
type TestResult struct {
	OK      bool           `json:"ok"`
	Message string         `json:"message"`
	Details map[string]any `json:"details"`
}

func testResultOf(res apitypes.OKMessage) TestResult {
	out := TestResult{OK: res.OK, Message: res.Message}
	if len(res.Details) > 0 {
		out.Details = res.Details
	}
	return out
}
