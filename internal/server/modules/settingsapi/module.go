// Package settingsapi exposes the instance settings store (package settings)
// over HTTP: GET/PATCH /api/v1/settings and GET /api/v1/settings/public.
package settingsapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/core"
	"github.com/infradash/infradash/internal/server/settings"
)

// store is the subset of *settings.Store used by the handlers.
type store interface {
	All() map[string]any
	Public() map[string]any
	Update(ctx context.Context, patch map[string]json.RawMessage) (map[string]any, error)
}

// auditor is the subset of *audit.Logger used by the handlers.
type auditor interface {
	Log(ctx context.Context, e audit.Entry)
}

// Module is the settings HTTP module.
type Module struct {
	settings store
	audit    auditor
	log      *slog.Logger
}

var _ core.Module = (*Module)(nil)

// New creates the module.
func New(d *core.Deps) (*Module, error) {
	if d.Settings == nil || d.Audit == nil {
		return nil, errors.New("settingsapi: settings store and audit logger are required")
	}
	return newModule(d.Settings, d.Audit, d.Log), nil
}

func newModule(s store, a auditor, log *slog.Logger) *Module {
	return &Module{settings: s, audit: a, log: log}
}

// Name implements core.Module.
func (m *Module) Name() string { return "settings" }

// Compile-time check that the concrete store satisfies the interface.
var _ store = (*settings.Store)(nil)
