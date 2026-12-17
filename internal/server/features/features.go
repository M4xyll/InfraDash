// Package features implements the optional feature modules an administrator
// can switch on and off (docs/api.md §2 "Modules"): backups, anti-DDoS and
// energy. Niche features stay out of the way of instances that do not use
// them: a disabled module disappears from the UI, its API answers
// 404 module_disabled and its background work idles. Its data is kept, so
// switching it back on restores everything.
//
// The switches are ordinary public settings ("features.<key>"), so they are
// cached in memory, validated, audited (settings.update) and readable by
// every authenticated client through GET /settings/public.
package features

import (
	"net/http"

	"github.com/M4xyll/InfraDash/internal/server/httpx"
	"github.com/M4xyll/InfraDash/internal/server/integrationsapi"
	"github.com/M4xyll/InfraDash/internal/server/settings"
)

// Feature keys.
const (
	Backups = "backups"
	DDoS    = "ddos"
	Energy  = "energy"
)

// settingKeys maps a feature to its setting.
var settingKeys = map[string]string{
	Backups: settings.FeatureBackups,
	DDoS:    settings.FeatureDDoS,
	Energy:  settings.FeatureEnergy,
}

// names are the human names used in error messages.
var names = map[string]string{
	Backups: "backups",
	DDoS:    "anti-DDoS",
	Energy:  "energy",
}

// Reader is the subset of *settings.Store the switches are read from.
type Reader interface {
	Bool(key string) bool
}

// Enabled reports whether feature f is switched on. Unknown features are
// reported enabled: only the listed modules can be switched off.
func Enabled(s Reader, f string) bool {
	key, ok := settingKeys[f]
	if !ok || s == nil {
		return true
	}
	return s.Bool(key)
}

// ErrDisabled is the error of every request reaching a disabled module.
func ErrDisabled(f string) *httpx.Error {
	name := names[f]
	if name == "" {
		name = f
	}
	return httpx.NewError(http.StatusNotFound, httpx.CodeModuleDisabled, "The "+name+" module is disabled")
}

// Gate is a middleware answering 404 module_disabled while feature f is off.
// The switch is read on every request (an in-memory map lookup), so a change
// applies at once without restarting the server.
func Gate(s Reader, f string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !Enabled(s, f) {
				httpx.WriteError(w, r, ErrDisabled(f))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// OfIntegrationCategory returns the feature an integration category belongs
// to, "" for categories that are always available.
func OfIntegrationCategory(category string) string {
	if category == integrationsapi.CategoryDDoS {
		return DDoS
	}
	return ""
}

// IntegrationCategoryEnabled reports whether the integrations of a category
// are available (their module is on).
func IntegrationCategoryEnabled(s Reader, category string) bool {
	f := OfIntegrationCategory(category)
	return f == "" || Enabled(s, f)
}
