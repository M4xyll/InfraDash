package notifications

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

func (m *Module) auditChannel(ctx context.Context, action, id string, failed bool, meta map[string]any) {
	m.audit.Log(ctx, audit.Entry{Action: action, TargetType: "notification_channel", TargetID: id, Failed: failed, Metadata: meta})
}

// toAPI converts a row; secrets are only decrypted to list their keys.
func (m *Module) toAPI(x channelRecord) Channel {
	sec, err := openSecrets(m.box, x.ID, x.SecretEnc)
	if err != nil {
		m.log.Warn("notifications: cannot decrypt channel secrets (secret key changed?)", "channel_id", x.ID)
	}
	return Channel{
		ID: x.ID, Name: x.Name, Type: x.Type, Config: x.Config,
		SecretFieldsSet: secretFieldsSet(sec), Events: x.Events, Enabled: x.Enabled,
		LastSentAt: x.LastSentAt, LastError: x.LastError, CreatedAt: x.CreatedAt, UpdatedAt: x.UpdatedAt,
	}
}

func (m *Module) listChannels(ctx context.Context) ([]Channel, error) {
	rows, err := listChannels(ctx, m.pool, false)
	if err != nil {
		return nil, err
	}
	out := make([]Channel, 0, len(rows))
	for _, x := range rows {
		out = append(out, m.toAPI(x))
	}
	return out, nil
}

func (m *Module) getChannel(ctx context.Context, id string) (Channel, error) {
	x, err := getChannel(ctx, m.pool, id, false)
	if err != nil {
		return Channel{}, err
	}
	return m.toAPI(x), nil
}

// createChannel validates and stores a new channel.
func (m *Module) createChannel(ctx context.Context, in *createRequest) (Channel, error) {
	v := httpx.NewValidator()
	name := validateName(v, in.Name)
	v.OneOf("type", in.Type, channelTypes...)
	if in.Events == nil {
		v.Add("events", "is required")
	}
	events := normalizeEvents(v, in.Events)
	var (
		cfg = map[string]any{}
		sec = map[string]string{}
	)
	if _, ok := typeSpecs[in.Type]; ok {
		cfg = normalizeConfig(v, in.Type, in.Config)
		validateSecretUpdates(v, in.Type, in.Secrets)
		sec = mergeSecrets(nil, in.Secrets)
		checkRequiredSecrets(v, in.Type, sec)
	}
	if err := v.Err(); err != nil {
		return Channel{}, err
	}
	rec := channelRecord{
		ID: uuid.NewString(), Name: name, Type: in.Type, Config: cfg, Events: events, Enabled: true,
	}
	if in.Enabled != nil {
		rec.Enabled = *in.Enabled
	}
	enc, err := sealSecrets(m.box, rec.ID, sec)
	if err != nil {
		return Channel{}, err
	}
	rec.SecretEnc = enc
	if err := insertChannel(ctx, m.pool, &rec); err != nil {
		return Channel{}, err
	}
	m.cache.invalidate()
	m.auditChannel(ctx, "notification.channel.create", rec.ID, false, map[string]any{
		"name": rec.Name, "type": rec.Type, "events": rec.Events, "enabled": rec.Enabled,
		"secret_fields_set": secretFieldsSet(sec),
	})
	return m.getChannel(ctx, rec.ID)
}

// updateChannel applies a partial update under a row lock (two concurrent
// PATCHes of different secret keys must not lose one another).
func (m *Module) updateChannel(ctx context.Context, id string, in *patchRequest) (Channel, error) {
	var meta map[string]any
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		cur, err := getChannel(ctx, tx, id, true)
		if err != nil {
			return err
		}
		curSecrets, err := openSecrets(m.box, cur.ID, cur.SecretEnc)
		if err != nil {
			// Undecryptable (key rotated): start empty so the required-secret
			// check asks the user to enter them again.
			m.log.Warn("notifications: cannot decrypt channel secrets (secret key changed?)", "channel_id", cur.ID)
		}
		next, changed, err := applyPatch(cur, curSecrets, in)
		if err != nil {
			return err
		}
		newSecrets := next.secrets
		next.rec.SecretEnc, err = sealSecrets(m.box, cur.ID, newSecrets)
		if err != nil {
			return err
		}
		if err := updateChannel(ctx, tx, &next.rec); err != nil {
			return err
		}
		meta = map[string]any{"name": next.rec.Name, "type": next.rec.Type, "fields": changed,
			"secret_fields_changed": changedSecretKeys(curSecrets, newSecrets)}
		return nil
	})
	if err != nil {
		return Channel{}, err
	}
	m.cache.invalidate()
	m.auditChannel(ctx, "notification.channel.update", id, false, meta)
	return m.getChannel(ctx, id)
}

// patched is the result of applyPatch.
type patched struct {
	rec     channelRecord
	secrets map[string]string
}

// applyPatch merges in over the current row and validates the result.
// Changing the type starts from empty config and secrets: they are per type.
func applyPatch(cur channelRecord, curSecrets map[string]string, in *patchRequest) (patched, []string, error) {
	v := httpx.NewValidator()
	next := cur
	changed := []string{}
	if in.Name != nil {
		next.Name = validateName(v, *in.Name)
		changed = append(changed, "name")
	}
	typeChanged := false
	if in.Type != nil && *in.Type != cur.Type {
		v.OneOf("type", *in.Type, channelTypes...)
		next.Type, typeChanged = *in.Type, true
		changed = append(changed, "type")
	}
	if err := v.Err(); err != nil {
		return patched{}, nil, err
	}
	cfg, base := cur.Config, curSecrets
	if typeChanged {
		cfg, base = map[string]any{}, map[string]string{}
	}
	if in.Config != nil {
		cfg = *in.Config
		changed = append(changed, "config")
	}
	next.Config = normalizeConfig(v, next.Type, cfg)
	validateSecretUpdates(v, next.Type, in.Secrets)
	sec := mergeSecrets(base, in.Secrets)
	checkRequiredSecrets(v, next.Type, sec)
	if in.Secrets != nil {
		changed = append(changed, "secrets")
	}
	if in.Events != nil {
		next.Events = normalizeEvents(v, *in.Events)
		changed = append(changed, "events")
	}
	if in.Enabled != nil {
		next.Enabled = *in.Enabled
		changed = append(changed, "enabled")
	}
	if err := v.Err(); err != nil {
		return patched{}, nil, err
	}
	return patched{rec: next, secrets: sec}, changed, nil
}

// deleteChannel removes a channel.
func (m *Module) deleteChannel(ctx context.Context, id string) error {
	name, typ, err := deleteChannel(ctx, m.pool, id)
	if err != nil {
		return err
	}
	m.cache.invalidate()
	m.auditChannel(ctx, "notification.channel.delete", id, false, map[string]any{"name": name, "type": typ})
	return nil
}
