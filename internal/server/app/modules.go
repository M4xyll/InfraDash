package app

import (
	"fmt"

	"github.com/M4xyll/InfraDash/internal/server/auth"
	"github.com/M4xyll/InfraDash/internal/server/core"
	"github.com/M4xyll/InfraDash/internal/server/integrationsapi"
	"github.com/M4xyll/InfraDash/internal/server/modules/auditlog"
	"github.com/M4xyll/InfraDash/internal/server/modules/ddos"
	"github.com/M4xyll/InfraDash/internal/server/modules/energy"
	"github.com/M4xyll/InfraDash/internal/server/modules/integrations"
	"github.com/M4xyll/InfraDash/internal/server/modules/inventory"
	"github.com/M4xyll/InfraDash/internal/server/modules/ipam"
	"github.com/M4xyll/InfraDash/internal/server/modules/monitoring"
	"github.com/M4xyll/InfraDash/internal/server/modules/notifications"
	"github.com/M4xyll/InfraDash/internal/server/modules/settingsapi"
	"github.com/M4xyll/InfraDash/internal/server/modules/storage"
	"github.com/M4xyll/InfraDash/internal/server/modules/system"
	"github.com/M4xyll/InfraDash/internal/server/modules/telemetry"
	"github.com/M4xyll/InfraDash/internal/server/modules/users"
	"github.com/M4xyll/InfraDash/internal/server/modules/views"
	"github.com/M4xyll/InfraDash/internal/server/realtime"
)

// kernel carries the services some constructors need beyond core.Deps.
type kernel struct {
	auth *auth.Service

	// integrationTypes collects the integration types contributed by the
	// modules built so far (see integrationTypeProvider); the integrations
	// module receives them when it is built.
	integrationTypes []integrationsapi.TypeDef
	// integrationsBuilt is set once the integrations module exists: a type
	// provider registered after it would silently never be offered.
	integrationsBuilt bool
}

// integrationTypeProvider is implemented by modules contributing integration
// types (e.g. the ddos module's providers). They must be registered before
// the integrations module.
type integrationTypeProvider interface {
	TypeDefs() []integrationsapi.TypeDef
}

// moduleSpec is one entry of the module registry.
type moduleSpec struct {
	// name tags the module's logger ("module" attribute).
	name  string
	build func(d *core.Deps, k *kernel) (core.Module, error)
}

// module adapts the standard constructor of a module package,
// New(d *core.Deps) (*Module, error), to a registry entry.
func module[M core.Module](name string, ctor func(*core.Deps) (M, error)) moduleSpec {
	return moduleSpec{name: name, build: func(d *core.Deps, _ *kernel) (core.Module, error) {
		m, err := ctor(d)
		if err != nil {
			return nil, err
		}
		return m, nil
	}}
}

// registry is THE list of server modules. Order matters only for route
// registration and Start order, and for integration type providers, which
// come before "integrations". Adding a module is one line.
func registry() []moduleSpec {
	return []moduleSpec{
		// ---- Platform -----------------------------------------------------
		{name: "auth", build: func(_ *core.Deps, k *kernel) (core.Module, error) { return k.auth.Module(), nil }},
		{name: "users", build: func(d *core.Deps, k *kernel) (core.Module, error) {
			m, err := users.New(d, k.auth)
			if err != nil {
				return nil, err
			}
			return m, nil
		}},
		module("audit", auditlog.New),
		module("settings", settingsapi.New),
		module("system", system.New),
		module("realtime", realtime.New),

		// ---- Feature modules ----------------------------------------------
		module("inventory", inventory.New),
		module("ipam", ipam.New),
		module("storage", storage.New),
		module("telemetry", telemetry.New),
		module("monitoring", monitoring.New),
		module("notifications", notifications.New),
		module("energy", energy.New),
		module("ddos", ddos.New), // integration type provider: before "integrations"
		{name: "integrations", build: buildIntegrations},
		module("views", views.New),
	}
}

// buildIntegrations builds the integrations module with the integration types
// contributed by the modules registered before it.
func buildIntegrations(d *core.Deps, k *kernel) (core.Module, error) {
	m, err := integrations.New(d, k.integrationTypes...)
	if err != nil {
		return nil, err
	}
	k.integrationsBuilt = true
	return m, nil
}

// buildModules instantiates every registered module.
func buildModules(sh *shared, k *kernel) ([]core.Module, error) {
	specs := registry()
	mods := make([]core.Module, 0, len(specs))
	names := make(map[string]bool, len(specs))
	for _, spec := range specs {
		m, err := spec.build(sh.depsFor(spec.name), k)
		if err != nil {
			return nil, fmt.Errorf("module %s: %w", spec.name, err)
		}
		if m == nil {
			return nil, fmt.Errorf("module %s: constructor returned nil", spec.name)
		}
		if names[m.Name()] {
			return nil, fmt.Errorf("module %s: duplicate module name %q", spec.name, m.Name())
		}
		names[m.Name()] = true
		if err := collectIntegrationTypes(k, spec.name, m); err != nil {
			return nil, err
		}
		mods = append(mods, m)
	}
	return mods, nil
}

// collectIntegrationTypes records the integration types of m, if it provides
// any, for the integrations module built later.
func collectIntegrationTypes(k *kernel, name string, m core.Module) error {
	p, ok := m.(integrationTypeProvider)
	if !ok {
		return nil
	}
	if k.integrationsBuilt {
		return fmt.Errorf("module %s: provides integration types but is registered after integrations", name)
	}
	k.integrationTypes = append(k.integrationTypes, p.TypeDefs()...)
	return nil
}
