package integrations

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/internal/server/audit"
	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// auditEntry builds the audit entry of an action on an integration. meta
// must never contain secret values.
func auditEntry(action string, x integrationRow, meta map[string]any, failed bool) audit.Entry {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["type"], meta["name"] = x.Type, x.Name
	return audit.Entry{Action: action, TargetType: "integration", TargetID: x.ID, Metadata: meta, Failed: failed}
}

func (m *Module) auditIntegration(ctx context.Context, action string, x integrationRow, meta map[string]any) {
	m.audit.Log(ctx, auditEntry(action, x, meta, false))
}

// toAPI converts a row; sec are its decrypted secrets (nil = decrypt here).
// base is the public base URL used for webhook URLs.
func (m *Module) toAPI(x integrationRow, sec map[string]string, base string) Integration {
	if sec == nil {
		var err error
		if sec, err = openSecrets(m.box, x.ID, x.SecretEnc); err != nil {
			m.log.Warn("integrations: stored secrets cannot be decrypted", "integration_id", x.ID)
		}
	}
	it := Integration{
		ID: x.ID, Type: x.Type, Name: x.Name, Config: x.Config, SecretFieldsSet: secretFieldsSet(sec),
		Enabled: x.Enabled, SyncIntervalSeconds: x.SyncIntervalSeconds, Status: x.Status,
		LastSyncAt: x.LastSyncAt, LastError: x.LastError, CreatedAt: x.CreatedAt, UpdatedAt: x.UpdatedAt,
	}
	if it.Config == nil {
		it.Config = map[string]any{}
	}
	if e, ok := m.reg.get(x.Type); ok && e.def.SupportsWebhook {
		u := base + "/api/hooks/" + e.def.Category + "/" + x.ID
		it.WebhookURL = &u
	}
	return it
}

func (m *Module) list(ctx context.Context, base string) ([]Integration, error) {
	rows, err := m.repo.list(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Integration, 0, len(rows))
	for _, x := range rows {
		if m.reg.hidden(x.Type) {
			continue
		}
		out = append(out, m.toAPI(x, nil, base))
	}
	return out, nil
}

func (m *Module) get(ctx context.Context, id, base string) (Integration, error) {
	x, err := getIntegration(ctx, m.pool, id, false)
	if err != nil {
		return Integration{}, err
	}
	if m.reg.hidden(x.Type) {
		return Integration{}, errIntegrationNotFound()
	}
	return m.toAPI(x, nil, base), nil
}

// create validates and stores a new integration. The id is generated here so
// the secrets can be encrypted with their row-binding AAD before the insert.
func (m *Module) create(ctx context.Context, in *createRequest, base string) (Integration, error) {
	v := httpx.NewValidator()
	row := integrationRow{
		ID: uuid.NewString(), Type: strings.TrimSpace(in.Type), Name: strings.TrimSpace(in.Name),
		Enabled: true, SyncIntervalSeconds: defaultSyncInterval,
	}
	validateName(v, row.Name)
	if in.Enabled != nil {
		row.Enabled = *in.Enabled
	}
	if in.SyncIntervalSeconds != nil {
		row.SyncIntervalSeconds = *in.SyncIntervalSeconds
		v.IntBetween("sync_interval_seconds", row.SyncIntervalSeconds, minSyncInterval, maxSyncInterval)
	}
	var sec map[string]string
	switch e, ok := m.reg.get(row.Type); {
	case row.Type == "":
		v.Add("type", "is required")
	case !ok:
		v.Add("type", "is not a known integration type")
	default:
		row.Config, sec = validateFields(v, e, fieldCheck{Config: in.Config, Secrets: mergeSecrets(e, nil, in.Secrets)})
	}
	if err := v.Err(); err != nil {
		return Integration{}, err
	}
	blob, err := sealSecrets(m.box, row.ID, sec)
	if err != nil {
		return Integration{}, err
	}
	row.SecretEnc = blob
	row.Status = statusPending
	if !row.Enabled {
		row.Status = statusDisabled
	}
	if err := insertIntegration(ctx, m.pool, &row); err != nil {
		return Integration{}, mapConflict(err)
	}
	m.auditIntegration(ctx, "integration.create", row, map[string]any{
		"enabled": row.Enabled, "secret_fields_set": secretFieldsSet(sec),
	})
	m.sched.reload()
	return m.toAPI(row, sec, base), nil
}

// update applies a partial update under a row lock (secrets are merged with
// the stored ones, so concurrent PATCHes must not interleave). Changing a
// credential target (e.g. the API URL) requires the stored secrets in the
// same request: see checkRetarget.
func (m *Module) update(ctx context.Context, id string, in *updateRequest, base string) (Integration, error) {
	var (
		row     integrationRow
		sec     map[string]string
		changed []string
	)
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		cur, err := getIntegration(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if m.reg.hidden(cur.Type) {
			return errIntegrationNotFound()
		}
		row, changed = cur, []string{}
		v := httpx.NewValidator()
		if in.Name != nil {
			row.Name = strings.TrimSpace(*in.Name)
			validateName(v, row.Name)
		}
		if in.SyncIntervalSeconds != nil {
			row.SyncIntervalSeconds = *in.SyncIntervalSeconds
			v.IntBetween("sync_interval_seconds", row.SyncIntervalSeconds, minSyncInterval, maxSyncInterval)
		}
		if in.Enabled != nil {
			row.Enabled = *in.Enabled
		}
		existing, decErr := openSecrets(m.box, id, cur.SecretEnc)
		sec = existing
		credsChanged := false
		if in.Config != nil || in.Secrets != nil {
			e, ok := m.reg.get(cur.Type)
			if !ok {
				return httpx.Conflict("This integration type is not available on this server: only name, enabled and sync_interval_seconds can be changed")
			}
			cfgIn := cur.Config
			if in.Config != nil {
				cfgIn = in.Config
			}
			cfg, newSec := validateFields(v, e, fieldCheck{
				Config:  cfgIn,
				Secrets: mergeSecrets(e, existing, in.Secrets),
				// Unreadable secrets the request does not replace stay as they are.
				SkipRequiredSecrets: decErr != nil && in.Secrets == nil,
			})
			if in.Config != nil {
				checkRetarget(v, e, retargetCheck{
					Before: cur.Config, After: cfg, Stored: mergeSecrets(e, existing, nil),
					Unreadable: decErr != nil, Patch: in.Secrets,
				})
			}
			if err := v.Err(); err != nil {
				return err
			}
			if !jsonEqual(cfg, cur.Config) {
				row.Config, credsChanged = cfg, true
				changed = append(changed, "config")
			}
			if in.Secrets != nil && (decErr != nil || !maps.Equal(newSec, existing)) {
				if row.SecretEnc, err = sealSecrets(m.box, id, newSec); err != nil {
					return err
				}
				sec, credsChanged = newSec, true
				changed = append(changed, "secrets")
			}
		}
		if err := v.Err(); err != nil {
			return err
		}
		changed = append(changed, basicChanges(cur, row)...)
		switch {
		case !row.Enabled:
			row.Status = statusDisabled
		case !cur.Enabled || credsChanged:
			// Settings changed: the previous outcome no longer applies.
			row.Status, row.LastError = statusPending, ""
		}
		return mapConflict(updateIntegration(ctx, tx, &row))
	})
	if err != nil {
		return Integration{}, err
	}
	m.auditIntegration(ctx, "integration.update", row, map[string]any{"fields": changed})
	m.sched.reload()
	return m.toAPI(row, sec, base), nil
}

func (m *Module) remove(ctx context.Context, id string) error {
	x, err := deleteIntegration(ctx, m.pool, id)
	if err != nil {
		return err
	}
	m.pve.rates.drop(id)
	m.auditIntegration(ctx, "integration.delete", x, nil)
	m.sched.reload()
	return nil
}

// basicChanges lists the plain fields that differ between two rows.
func basicChanges(before, after integrationRow) []string {
	out := []string{}
	if before.Name != after.Name {
		out = append(out, "name")
	}
	if before.Enabled != after.Enabled {
		out = append(out, "enabled")
	}
	if before.SyncIntervalSeconds != after.SyncIntervalSeconds {
		out = append(out, "sync_interval_seconds")
	}
	return out
}

func validateName(v *httpx.Validator, name string) {
	v.Required("name", name)
	v.MaxLen("name", name, maxNameLen)
	v.NoControlChars("name", name, false)
}

// jsonEqual compares two configurations by their JSON encoding (maps are
// encoded with sorted keys; numbers decoded from the database are float64
// like the normalized ones).
func jsonEqual(a, b map[string]any) bool {
	ja, errA := json.Marshal(a)
	jb, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(ja, jb)
}

// mapConflict turns the name uniqueness violation into a clear 409.
func mapConflict(err error) error {
	if err != nil && db.IsUniqueViolation(err) && db.ConstraintName(err) == "integrations_name_key" {
		return httpx.Conflict("An integration with this name already exists").WithCause(err)
	}
	return err
}
