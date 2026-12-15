// Package integrationsapi is the contract between the integrations module
// (registry, CRUD, encrypted credentials, scheduler) and the packages that
// provide integration types (Proxmox sync, anti-DDoS providers, future
// integrations). Adding an integration = providing a TypeDef; the UI form is
// generated from its Fields.
package integrationsapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/apitypes"
	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/secrets"
)

// Categories.
const (
	CategoryHypervisor = "hypervisor"
	CategoryDDoS       = "ddos"
)

// FieldType is the UI/validation type of a configuration field.
type FieldType string

const (
	FieldString     FieldType = "string"
	FieldURL        FieldType = "url"
	FieldNumber     FieldType = "number"
	FieldBoolean    FieldType = "boolean"
	FieldSelect     FieldType = "select"
	FieldPassword   FieldType = "password"
	FieldStringList FieldType = "string_list"
	FieldTextarea   FieldType = "textarea"
)

// Option is a select option.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Field describes one configuration field (docs/api.md IntegrationField).
// Secret fields are stored encrypted, never returned by the API.
type Field struct {
	Key         string    `json:"key"`
	Label       string    `json:"label"`
	Type        FieldType `json:"type"`
	Required    bool      `json:"required"`
	Secret      bool      `json:"secret"`
	Default     any       `json:"default,omitempty"`
	Options     []Option  `json:"options,omitempty"`
	Help        string    `json:"help,omitempty"`
	Placeholder string    `json:"placeholder,omitempty"`
	// CredentialTarget marks a non-secret field deciding where the stored
	// secrets are sent (a host name, an account endpoint...). Changing it
	// requires the stored secrets to be entered again in the same update:
	// secrets are write-only, and keeping them across a retarget would let a
	// holder of integrations:write point the integration at a host they
	// control and capture the credentials on the next test or sync. URL
	// fields are always credential targets; set this on other fields that
	// select a destination. Not part of the API (the UI asks for the secrets
	// again when the server answers 422).
	CredentialTarget bool `json:"-"`
}

// TypeDef defines an integration type (docs/api.md IntegrationType).
type TypeDef struct {
	Type            string  `json:"type"`
	Category        string  `json:"category"`
	Name            string  `json:"name"`
	Description     string  `json:"description"`
	Fields          []Field `json:"fields"`
	SupportsSync    bool    `json:"supports_sync"`
	SupportsWebhook bool    `json:"supports_webhook"`
	// New builds a Runner for a configured instance. It is called for every
	// test/sync with the current configuration, so runners may be stateless;
	// state that must survive between syncs (e.g. rate trackers) should be kept
	// by the provider package keyed by Instance.ID.
	New func(inst *Instance) (Runner, error) `json:"-"`
	// Validate optionally checks a configuration when it is created or
	// updated, once the generic field validation passed: formats and
	// cross-field rules the field types cannot express. Mistakes are then
	// answered with a 422 instead of failing at the first test or sync.
	// Config and Secrets are normalized; secrets the request did not send
	// are the stored ones (absent when they cannot be decrypted), so
	// presence is not this hook's concern.
	Validate func(inst *Instance) []ConfigError `json:"-"`
}

// ConfigError is a configuration problem reported by TypeDef.Validate. The
// API returns it under "config.<Field>" or "secrets.<Field>"; Message is
// shown to the user, so it must never quote a secret value.
type ConfigError struct {
	Field   string
	Message string
}

// Runner executes an integration instance.
type Runner interface {
	// Test checks connectivity/credentials without side effects.
	Test(ctx context.Context) (apitypes.OKMessage, error)
	// Sync performs one synchronisation (only called when SupportsSync).
	Sync(ctx context.Context) (apitypes.OKMessage, error)
}

// Instance is a configured integration with decrypted secrets.
type Instance struct {
	ID           string
	Type         string
	Name         string
	Enabled      bool
	Config       map[string]any
	Secrets      map[string]string
	SyncInterval time.Duration
}

// SecretAAD binds an integration's encrypted secrets to its row.
func SecretAAD(integrationID string) []byte { return []byte("integration:" + integrationID) }

// ErrNotFound is returned by LoadInstance for unknown integrations.
var ErrNotFound = errors.New("integration not found")

// LoadInstance loads and decrypts an integration (used by webhook handlers and
// the scheduler).
func LoadInstance(ctx context.Context, pool *pgxpool.Pool, box *secrets.Box, id string) (*Instance, error) {
	var (
		inst      Instance
		configRaw []byte
		secretEnc []byte
		interval  int
	)
	err := pool.QueryRow(ctx, `
		SELECT id::text, type, name, enabled, config, secret_enc, sync_interval_seconds
		FROM integrations WHERE id = $1`, id).
		Scan(&inst.ID, &inst.Type, &inst.Name, &inst.Enabled, &configRaw, &secretEnc, &interval)
	if err != nil {
		if db.IsNoRows(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	inst.SyncInterval = time.Duration(interval) * time.Second
	inst.Config = map[string]any{}
	if len(configRaw) > 0 {
		if err := json.Unmarshal(configRaw, &inst.Config); err != nil {
			return nil, fmt.Errorf("decode integration config: %w", err)
		}
	}
	inst.Secrets = map[string]string{}
	if len(secretEnc) > 0 {
		if err := box.DecryptJSON(secretEnc, SecretAAD(inst.ID), &inst.Secrets); err != nil {
			return nil, fmt.Errorf("decrypt integration secrets: %w", err)
		}
	}
	return &inst, nil
}

// RecordInboundDelivery marks an enabled inbound integration (webhook type,
// no sync) healthy after it delivered a verified payload: such types have no
// sync whose outcome would otherwise set status/last_sync_at, so without this
// they would stay "pending" until someone clicks Test. updated_at is left
// alone on purpose: it versions the configuration, not the runtime state.
func RecordInboundDelivery(ctx context.Context, pool *pgxpool.Pool, id string) error {
	_, err := pool.Exec(ctx, `
		UPDATE integrations SET status = 'ok', last_error = '', last_sync_at = now()
		WHERE id = $1 AND enabled`, id)
	return err
}

// --- typed accessors -----------------------------------------------------------

// String returns a string config value ("" when absent).
func (i *Instance) String(key string) string {
	switch v := i.Config[key].(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}

// Bool returns a boolean config value (def when absent or invalid).
func (i *Instance) Bool(key string, def bool) bool {
	switch v := i.Config[key].(type) {
	case bool:
		return v
	case string:
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}

// Int returns an integer config value (def when absent or invalid).
func (i *Instance) Int(key string, def int) int {
	switch v := i.Config[key].(type) {
	case float64:
		return int(v)
	case string:
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

// StringList returns a list config value (accepts JSON arrays or newline/comma
// separated strings). []string is the form of a freshly validated
// configuration (TypeDef.Validate), []any the form loaded from the database.
func (i *Instance) StringList(key string) []string {
	var out []string
	switch v := i.Config[key].(type) {
	case []any:
		for _, x := range v {
			if s, ok := x.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	case []string:
		for _, s := range v {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
	case string:
		for _, s := range strings.FieldsFunc(v, func(r rune) bool { return r == '\n' || r == ',' }) {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

// Secret returns a decrypted secret value ("" when absent).
func (i *Instance) Secret(key string) string { return i.Secrets[key] }
