package features

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/M4xyll/InfraDash/internal/server/integrationsapi"
	"github.com/M4xyll/InfraDash/internal/server/settings"
)

type fakeSettings map[string]bool

func (f fakeSettings) Bool(key string) bool { return f[key] }

func TestEnabled(t *testing.T) {
	s := fakeSettings{settings.FeatureBackups: true, settings.FeatureDDoS: false}
	if !Enabled(s, Backups) {
		t.Error("backups should be enabled")
	}
	if Enabled(s, DDoS) {
		t.Error("ddos should be disabled")
	}
	if Enabled(s, Energy) {
		t.Error("energy should be disabled (unset)")
	}
	if !Enabled(s, "ipam") {
		t.Error("unknown features cannot be switched off")
	}
	if !Enabled(nil, Energy) {
		t.Error("a nil reader enables everything")
	}
}

func TestGate(t *testing.T) {
	s := fakeSettings{settings.FeatureEnergy: false}
	h := Gate(s, Energy)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/energy/summary", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("disabled: status %d, want 404", rec.Code)
	}
	var body struct {
		Error struct{ Code, Message string } `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != "module_disabled" || body.Error.Message != "The energy module is disabled" {
		t.Fatalf("unexpected error %+v", body.Error)
	}

	// The switch is read per request: enabling applies immediately.
	s[settings.FeatureEnergy] = true
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/energy/summary", nil))
	if rec.Code != http.StatusTeapot {
		t.Fatalf("enabled: status %d, want the handler's", rec.Code)
	}
}

func TestIntegrationCategoryEnabled(t *testing.T) {
	s := fakeSettings{settings.FeatureDDoS: false}
	if IntegrationCategoryEnabled(s, integrationsapi.CategoryDDoS) {
		t.Error("ddos integrations follow the ddos module")
	}
	if !IntegrationCategoryEnabled(s, integrationsapi.CategoryHypervisor) {
		t.Error("hypervisor integrations are always available")
	}
	s[settings.FeatureDDoS] = true
	if !IntegrationCategoryEnabled(s, integrationsapi.CategoryDDoS) {
		t.Error("ddos integrations available once the module is on")
	}
}
