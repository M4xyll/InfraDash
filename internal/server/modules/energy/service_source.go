package energy

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/M4xyll/InfraDash/internal/server/apitypes"
	"github.com/M4xyll/InfraDash/internal/server/audit"
	"github.com/M4xyll/InfraDash/internal/server/db"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// apiStatus is the status the API reports for a source.
func apiStatus(s sourceRow) string {
	if !s.Enabled {
		return statusDisabled
	}
	return s.Status
}

// sourceToAPI renders a source (secret values are never returned).
func (m *Module) sourceToAPI(s sourceRow, sec map[string]string, outlets []outletRow) (Source, error) {
	cfg, err := s.config()
	if err != nil {
		return Source{}, err
	}
	raw, err := json.Marshal(cfg.value())
	if err != nil {
		return Source{}, err
	}
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		return Source{}, err
	}
	out := Source{
		Asset: s.Asset, Type: s.Type, Enabled: s.Enabled, PollIntervalSeconds: s.PollInterval,
		Config: config, SecretFieldsSet: secretFieldsSet(sec), Outlets: []Outlet{},
		Status: apiStatus(s), LastError: s.LastError, LastReadingAt: s.LastReadingAt,
		LastWatts: roundPtr(s.LastWatts, wattsDecimals), CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
	for _, o := range outlets {
		out.Outlets = append(out.Outlets, Outlet{PDU: apitypes.NamedRef{ID: o.PDUID, Name: o.PDUName}, Outlet: o.Outlet})
	}
	return out, nil
}

// openSource decrypts the secrets of a source (none when undecryptable).
func (m *Module) openSource(s sourceRow) map[string]string {
	sec, err := open(m.box, sourceAAD(s.AssetID), s.SecretsEnc)
	if err != nil {
		m.log.Warn("energy: cannot decrypt source secrets", "asset_id", s.AssetID)
	}
	return sec
}

// getSourceAPI returns the source of a server.
func (m *Module) getSourceAPI(ctx context.Context, assetID string) (Source, error) {
	s, err := getSource(ctx, m.pool, assetID, false)
	if err != nil {
		return Source{}, err
	}
	outlets, err := listOutlets(ctx, m.pool, []string{assetID})
	if err != nil {
		return Source{}, err
	}
	return m.sourceToAPI(s, m.openSource(s), outlets[assetID])
}

// putSource creates or replaces the source of a server. Secrets merge with
// the stored ones while the type is unchanged (provided keys replaced,
// missing kept, "" clears); a new type starts from no secret. Moving the
// credentials to another destination requires sending them again.
func (m *Module) putSource(ctx context.Context, assetID string, in *sourceRequest) (Source, error) {
	var created bool
	var changedSecrets []string
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		asset, err := getAsset(ctx, tx, assetID)
		if err != nil {
			return err
		}
		if asset.Ref.Kind != "server" {
			return httpx.FieldError("asset_id",
				"power can only be tracked for servers: a VM or container draw cannot be measured on its own")
		}
		cur, err := getSource(ctx, tx, assetID, true)
		switch {
		case err == nil:
		case isNotFound(err):
			created = true
		default:
			return err
		}

		v := httpx.NewValidator()
		typ := strings.TrimSpace(in.Type)
		v.OneOf("type", typ, TypeRedfish, TypeIPMI, TypePDU, TypeManual)
		row := sourceRow{AssetID: assetID, Type: typ, Enabled: true, PollInterval: defaultPollInterval}
		if in.Enabled != nil {
			row.Enabled = *in.Enabled
		}
		if in.PollIntervalSeconds != nil {
			row.PollInterval = *in.PollIntervalSeconds
		}
		v.IntBetween("poll_interval_seconds", row.PollInterval, minPollInterval, maxPollInterval)
		if !v.Valid() {
			return v.Err()
		}
		cfg := decodeConfig(typ, in.Config, v)
		if typ == TypePDU {
			validateOutlets(v, in.Outlets)
		} else if len(in.Outlets) > 0 {
			v.Add("outlets", "are only used by pdu sources")
		}

		var stored map[string]string
		if !created && cur.Type == typ {
			stored = m.openSource(cur)
			if oldCfg, err := cur.config(); err == nil {
				field, oldTarget := oldCfg.target()
				if _, newTarget := cfg.target(); field != "" && newTarget != oldTarget {
					checkRetarget(v, "config."+field, stored, in.Secrets)
				}
			}
		}
		sec := mergeSecrets(stored, in.Secrets)
		validateSourceSecrets(v, typ, in.Secrets, sec)
		if err := v.Err(); err != nil {
			return err
		}

		if row.ConfigRaw, err = json.Marshal(cfg.value()); err != nil {
			return err
		}
		if row.SecretsEnc, err = seal(m.box, sourceAAD(assetID), sec); err != nil {
			return err
		}
		if err := upsertSource(ctx, tx, &row); err != nil {
			return err
		}
		changedSecrets = changedKeys(stored, sec)
		outlets := in.Outlets
		if typ != TypePDU {
			outlets = nil
		}
		return replaceOutlets(ctx, tx, assetID, outlets)
	})
	if err != nil {
		return Source{}, err
	}
	action := "energy.source.update"
	if created {
		action = "energy.source.create"
	}
	m.audit.Log(ctx, audit.Entry{
		Action: action, TargetType: "asset", TargetID: assetID,
		Metadata: map[string]any{"type": in.Type, "secret_fields_changed": changedSecrets},
	})
	m.poller.reload()
	return m.getSourceAPI(ctx, assetID)
}

func isNotFound(err error) bool {
	e, ok := httpx.AsError(err)
	return ok && e.Code == httpx.CodeNotFound
}

// changedKeys lists, sorted, the secret names whose value changed (names
// only, for the audit log).
func changedKeys(a, b map[string]string) []string {
	out := []string{}
	for k, v := range b {
		if a[k] != v {
			out = append(out, k)
		}
	}
	for k := range a {
		if _, ok := b[k]; !ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// removeSource deletes the source of a server; its energy history stays.
func (m *Module) removeSource(ctx context.Context, assetID string) error {
	s, err := getSource(ctx, m.pool, assetID, false)
	if err != nil {
		return err
	}
	if err := deleteSource(ctx, m.pool, assetID); err != nil {
		return err
	}
	m.audit.Log(ctx, audit.Entry{
		Action: "energy.source.delete", TargetType: "asset", TargetID: assetID,
		Metadata: map[string]any{"type": s.Type, "name": s.Asset.Name},
	})
	m.poller.reload()
	return nil
}

// readOnce reads a source with its stored secrets and outlets.
func (m *Module) readOnce(ctx context.Context, s sourceRow, pdus map[string]pduTarget) (float64, error) {
	cfg, err := s.config()
	if err != nil {
		return 0, errors.New("the stored configuration is invalid: save the source again")
	}
	sec, err := open(m.box, sourceAAD(s.AssetID), s.SecretsEnc)
	if err != nil {
		return 0, errors.New("the stored credentials cannot be decrypted: enter them again")
	}
	var outlets []outletRow
	if s.Type == TypePDU {
		byAsset, err := listOutlets(ctx, m.pool, []string{s.AssetID})
		if err != nil {
			return 0, err
		}
		outlets = byAsset[s.AssetID]
		if pdus == nil {
			if pdus, err = m.loadPDUTargets(ctx); err != nil {
				return 0, err
			}
		}
	}
	return m.reader.readSource(ctx, s, cfg, sec, outlets, pdus)
}

// testSource reads the stored source of a server once, without recording.
func (m *Module) testSource(ctx context.Context, assetID string) (TestResult, error) {
	s, err := getSource(ctx, m.pool, assetID, false)
	if err != nil {
		return TestResult{}, err
	}
	watts, err := m.readOnce(ctx, s, nil)
	res := testResult([]float64{watts}, err)
	m.audit.Log(ctx, audit.Entry{
		Action: "energy.source.test", TargetType: "asset", TargetID: assetID, Failed: !res.OK,
		Metadata: map[string]any{"type": s.Type, "name": s.Asset.Name},
	})
	return res, nil
}
