// Package settings is the typed, validated, cached key/value store behind
// GET/PATCH /api/v1/settings. Definitions (keys, defaults, ranges) are the
// contract of docs/api.md §2.
package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/M4xyll/InfraDash/internal/server/httpx"
)

// Keys.
const (
	InstanceName              = "instance.name"
	InstancePublicURL         = "instance.public_url"
	BandwidthTotalCapacity    = "bandwidth.total_capacity_mbps"
	RealtimeUpdateMs          = "realtime.update_ms"
	MetricsRawRetentionHours  = "metrics.raw_retention_hours"
	MetricsRollupRetention    = "metrics.rollup_retention_days"
	MonitoringResultRetention = "monitoring.results_retention_days"
	AuditRetentionDays        = "audit.retention_days"
	SessionIdleMinutes        = "security.session_idle_minutes"
	SessionMaxHours           = "security.session_max_hours"
	Require2FA                = "security.require_2fa"
	AlertsStorageWarnPct      = "alerts.storage_warn_pct"
	AlertsBandwidthWarnPct    = "alerts.bandwidth_warn_pct"
	EnergyHourlyRetention     = "energy.hourly_retention_days"

	// Optional feature modules (package features): public so every client
	// knows which parts of the UI to show.
	FeatureBackups = "features.backups"
	FeatureDDoS    = "features.ddos"
	FeatureEnergy  = "features.energy"
)

type kind int

const (
	kindString kind = iota
	kindInt
	kindBool
)

type definition struct {
	kind     kind
	def      any
	min, max int64 // ints
	maxLen   int   // strings
	public   bool
	validate func(string) error
}

var definitions = map[string]definition{
	InstanceName:              {kind: kindString, def: "InfraDash", maxLen: 64, public: true, validate: nonEmpty},
	InstancePublicURL:         {kind: kindString, def: "", maxLen: 512, validate: optionalHTTPURL},
	BandwidthTotalCapacity:    {kind: kindInt, def: int64(0), min: 0, max: 100_000_000},
	RealtimeUpdateMs:          {kind: kindInt, def: int64(5000), min: 500, max: 10_000, public: true},
	MetricsRawRetentionHours:  {kind: kindInt, def: int64(48), min: 6, max: 720},
	MetricsRollupRetention:    {kind: kindInt, def: int64(90), min: 7, max: 1095},
	MonitoringResultRetention: {kind: kindInt, def: int64(30), min: 1, max: 365},
	AuditRetentionDays:        {kind: kindInt, def: int64(365), min: 30, max: 3650},
	SessionIdleMinutes:        {kind: kindInt, def: int64(720), min: 5, max: 10080},
	SessionMaxHours:           {kind: kindInt, def: int64(168), min: 1, max: 2160},
	Require2FA:                {kind: kindBool, def: false},
	AlertsStorageWarnPct:      {kind: kindInt, def: int64(85), min: 50, max: 100, public: true},
	AlertsBandwidthWarnPct:    {kind: kindInt, def: int64(80), min: 10, max: 100, public: true},
	EnergyHourlyRetention:     {kind: kindInt, def: int64(730), min: 30, max: 3650},
	// Backups and anti-DDoS existed before modules could be switched off:
	// they default to on so an upgrade hides nothing.
	FeatureBackups: {kind: kindBool, def: true, public: true},
	FeatureDDoS:    {kind: kindBool, def: true, public: true},
	FeatureEnergy:  {kind: kindBool, def: false, public: true},
}

// Store caches settings in memory; reads never hit the database.
type Store struct {
	db     *pgxpool.Pool
	mu     sync.RWMutex
	values map[string]any // string | int64 | bool
}

// NewStore loads stored values over the defaults.
func NewStore(ctx context.Context, db *pgxpool.Pool) (*Store, error) {
	s := &Store{db: db, values: map[string]any{}}
	for k, d := range definitions {
		s.values[k] = d.def
	}
	rows, err := db.Query(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return nil, fmt.Errorf("load settings: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		var raw json.RawMessage
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, err
		}
		d, ok := definitions[key]
		if !ok {
			continue // obsolete key
		}
		if v, err := decode(d, raw); err == nil {
			s.values[key] = v
		}
	}
	return s, rows.Err()
}

// String returns a string setting.
func (s *Store) String(key string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, _ := s.values[key].(string)
	return v
}

// Int returns an integer setting.
func (s *Store) Int(key string) int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, _ := s.values[key].(int64)
	return v
}

// Bool returns a boolean setting.
func (s *Store) Bool(key string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, _ := s.values[key].(bool)
	return v
}

// All returns a copy of every setting.
func (s *Store) All() map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]any, len(s.values))
	for k, v := range s.values {
		out[k] = v
	}
	return out
}

// Public returns the settings readable by any authenticated user.
func (s *Store) Public() map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := map[string]any{}
	for k, d := range definitions {
		if d.public {
			out[k] = s.values[k]
		}
	}
	return out
}

// Update validates and persists a partial update atomically. On validation
// failure nothing is written and a 422 *httpx.Error is returned.
func (s *Store) Update(ctx context.Context, patch map[string]json.RawMessage) (map[string]any, error) {
	v := httpx.NewValidator()
	decoded := make(map[string]any, len(patch))
	for key, raw := range patch {
		d, ok := definitions[key]
		if !ok {
			v.Add(key, "is not a known setting")
			continue
		}
		val, err := decode(d, raw)
		if err != nil {
			v.Add(key, err.Error())
			continue
		}
		decoded[key] = val
	}
	if err := v.Err(); err != nil {
		return nil, err
	}

	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		for key, val := range decoded {
			raw, err := json.Marshal(val)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO settings (key, value, updated_at) VALUES ($1, $2, now())
				ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`,
				key, raw); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	for k, val := range decoded {
		s.values[k] = val
	}
	s.mu.Unlock()
	return s.All(), nil
}

// Set is a convenience for internal callers (e.g. setup sets instance.name).
func (s *Store) Set(ctx context.Context, key string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = s.Update(ctx, map[string]json.RawMessage{key: raw})
	return err
}

func decode(d definition, raw json.RawMessage) (any, error) {
	switch d.kind {
	case kindString:
		var sv string
		if err := json.Unmarshal(raw, &sv); err != nil {
			return nil, fmt.Errorf("must be a string")
		}
		sv = strings.TrimSpace(sv)
		if d.maxLen > 0 && len(sv) > d.maxLen {
			return nil, fmt.Errorf("must be at most %d characters", d.maxLen)
		}
		if d.validate != nil {
			if err := d.validate(sv); err != nil {
				return nil, err
			}
		}
		return sv, nil
	case kindInt:
		var f float64
		if err := json.Unmarshal(raw, &f); err != nil || f != float64(int64(f)) {
			return nil, fmt.Errorf("must be an integer")
		}
		n := int64(f)
		if n < d.min || n > d.max {
			return nil, fmt.Errorf("must be between %d and %d", d.min, d.max)
		}
		return n, nil
	case kindBool:
		var b bool
		if err := json.Unmarshal(raw, &b); err != nil {
			return nil, fmt.Errorf("must be a boolean")
		}
		return b, nil
	}
	return nil, fmt.Errorf("unsupported setting")
}

func nonEmpty(s string) error {
	if s == "" {
		return fmt.Errorf("is required")
	}
	return nil
}

func optionalHTTPURL(s string) error {
	if s == "" || httpx.IsHTTPURL(s) {
		return nil
	}
	return fmt.Errorf("must be an absolute http(s) URL")
}
