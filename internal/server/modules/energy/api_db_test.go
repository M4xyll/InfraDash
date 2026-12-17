package energy

import (
	"net/http"
	"strings"
	"testing"

	"github.com/M4xyll/InfraDash/internal/server/auth/authtest"
)

func TestModuleSwitch(t *testing.T) {
	e := newEnv(t)
	e.setFeature(false)
	r := e.call(http.MethodGet, "/api/v1/energy/summary", nil, http.StatusNotFound)
	if code := r.ErrorCode(); code != "module_disabled" {
		t.Fatalf("code %q", code)
	}
	e.setFeature(true)
	e.call(http.MethodGet, "/api/v1/energy/summary", nil, http.StatusOK)
}

func TestTariffs(t *testing.T) {
	e := newEnv(t)
	paris := e.location("Paris DC")

	def := decode[Tariff](t, e.call(http.MethodPost, "/api/v1/energy/tariffs",
		map[string]any{"currency": "eur", "price_per_kwh": 0.2, "effective_from": "2026-01-01"}, http.StatusCreated))
	if def.Location != nil || def.Currency != "EUR" || !def.Current || def.EffectiveTo != nil {
		t.Fatalf("default tariff %+v", def)
	}
	old := decode[Tariff](t, e.call(http.MethodPost, "/api/v1/energy/tariffs",
		map[string]any{"location_id": paris, "currency": "USD", "price_per_kwh": 0.1, "effective_from": "2026-01-01"}, http.StatusCreated))
	e.call(http.MethodPost, "/api/v1/energy/tariffs",
		map[string]any{"location_id": paris, "currency": "USD", "price_per_kwh": 0.15, "effective_from": "2026-04-10"}, http.StatusCreated)
	// Same location, same start: conflict.
	e.call(http.MethodPost, "/api/v1/energy/tariffs",
		map[string]any{"location_id": paris, "currency": "USD", "price_per_kwh": 0.3, "effective_from": "2026-04-10"}, http.StatusConflict)

	list := decode[struct{ Items []Tariff }](t, e.call(http.MethodGet, "/api/v1/energy/tariffs", nil, http.StatusOK)).Items
	if len(list) != 3 || list[0].Location != nil {
		t.Fatalf("list %+v", list)
	}
	// Paris newest first: the April tariff is current, January ends when April starts.
	if !list[1].Current || list[1].PricePerKWh != 0.15 || list[2].Current || *list[2].EffectiveTo != "2026-04-10" {
		t.Fatalf("paris tariffs %+v %+v", list[1], list[2])
	}
	if got := decode[struct{ Items []Tariff }](t, e.call(http.MethodGet, "/api/v1/energy/tariffs?location_id=none", nil, http.StatusOK)).Items; len(got) != 1 {
		t.Fatalf("default filter: %d", len(got))
	}

	r := e.call(http.MethodPatch, "/api/v1/energy/tariffs/"+old.ID, map[string]any{"location_id": nil}, http.StatusUnprocessableEntity)
	if errorDetails(t, r)["location_id"] == "" {
		t.Fatal("location change accepted")
	}
	up := decode[Tariff](t, e.call(http.MethodPatch, "/api/v1/energy/tariffs/"+old.ID, map[string]any{"price_per_kwh": 0.11}, http.StatusOK))
	if up.PricePerKWh != 0.11 || up.Currency != "USD" {
		t.Fatalf("patched %+v", up)
	}
	e.call(http.MethodDelete, "/api/v1/energy/tariffs/"+old.ID, nil, http.StatusNoContent)
	e.call(http.MethodDelete, "/api/v1/energy/tariffs/"+old.ID, nil, http.StatusNotFound)
	if n := countAudit(t, e.pool, "energy.tariff.create"); n != 3 {
		t.Errorf("tariff.create audited %d times", n)
	}
}

func TestSourceLifecycle(t *testing.T) {
	e := newEnv(t)
	srv := e.asset("server", "srv-01", nil, nil)
	vm := e.asset("vm", "vm-01", nil, &srv)
	path := "/api/v1/energy/servers/" + srv

	e.call(http.MethodGet, path, nil, http.StatusNotFound)
	r := e.call(http.MethodPut, "/api/v1/energy/servers/"+vm,
		map[string]any{"type": "manual", "config": map[string]any{"watts": 50}}, http.StatusUnprocessableEntity)
	if errorDetails(t, r)["asset_id"] == "" {
		t.Fatal("a VM source was accepted")
	}

	s := decode[Source](t, e.call(http.MethodPut, path,
		map[string]any{"type": "manual", "config": map[string]any{"watts": 180}}, http.StatusOK))
	if s.Type != TypeManual || s.Config["watts"].(float64) != 180 || s.Status != statusPending ||
		s.PollIntervalSeconds != 60 || len(s.SecretFieldsSet) != 0 || s.Outlets == nil {
		t.Fatalf("manual source %+v", s)
	}

	// Redfish needs a password, then keeps it while the URL stays.
	rf := map[string]any{"url": "https://10.0.0.5", "username": "root"}
	r = e.call(http.MethodPut, path, map[string]any{"type": "redfish", "config": rf}, http.StatusUnprocessableEntity)
	if errorDetails(t, r)["secrets.password"] == "" {
		t.Fatal("redfish without password accepted")
	}
	s = decode[Source](t, e.call(http.MethodPut, path,
		map[string]any{"type": "redfish", "config": rf, "secrets": map[string]any{"password": "calvin"}}, http.StatusOK))
	if strings.Join(s.SecretFieldsSet, ",") != "password" || s.Config["verify_tls"] != true {
		t.Fatalf("redfish source %+v", s)
	}
	if strings.Contains(string(e.call(http.MethodGet, path, nil, http.StatusOK).Body), "calvin") {
		t.Fatal("the password is returned")
	}
	rf["chassis_id"] = "System.Embedded.1"
	s = decode[Source](t, e.call(http.MethodPut, path, map[string]any{"type": "redfish", "config": rf, "enabled": false}, http.StatusOK))
	if s.Enabled || s.Status != statusDisabled {
		t.Fatalf("disabled source %+v", s)
	}

	// Pointing the stored password at another host requires it again.
	rf["url"] = "https://attacker.example"
	r = e.call(http.MethodPut, path, map[string]any{"type": "redfish", "config": rf}, http.StatusUnprocessableEntity)
	if !strings.Contains(errorDetails(t, r)["secrets.password"], "config.url changes") {
		t.Fatalf("retarget: %s", r.Body)
	}
	s = decode[Source](t, e.call(http.MethodPut, path,
		map[string]any{"type": "redfish", "config": rf, "secrets": map[string]any{"password": "new"}}, http.StatusOK))
	// PUT replaces the whole source: an omitted enabled means true.
	if !s.Enabled || s.Status != statusPending {
		t.Fatalf("enabled defaults to true on PUT: %+v", s)
	}

	e.call(http.MethodDelete, path, nil, http.StatusNoContent)
	e.call(http.MethodDelete, path, nil, http.StatusNotFound)
	if n := countAudit(t, e.pool, "energy.source.update"); n != 3 {
		t.Errorf("source.update audited %d times", n)
	}
	if n := countAudit(t, e.pool, "energy.source.create"); n != 1 {
		t.Errorf("source.create audited %d times", n)
	}
}

func TestPDUsAndOutlets(t *testing.T) {
	e := newEnv(t)
	a := e.asset("server", "srv-a", nil, nil)
	b := e.asset("server", "srv-b", nil, nil)

	r := e.call(http.MethodPost, "/api/v1/energy/pdus",
		map[string]any{"name": "PDU A", "host": "10.0.0.20", "snmp_version": "v2c", "profile": "apc"}, http.StatusUnprocessableEntity)
	if errorDetails(t, r)["secrets.community"] == "" {
		t.Fatal("v2c PDU without community accepted")
	}
	pduA := decode[PDU](t, e.call(http.MethodPost, "/api/v1/energy/pdus", map[string]any{
		"name": "PDU A", "host": "10.0.0.20", "snmp_version": "v2c", "profile": "apc",
		"secrets": map[string]any{"community": "s3cret"},
	}, http.StatusCreated))
	pduB := decode[PDU](t, e.call(http.MethodPost, "/api/v1/energy/pdus", map[string]any{
		"name": "PDU B", "host": "10.0.0.21", "snmp_version": "v3", "profile": "raritan",
		"v3_username": "infradash", "v3_auth_protocol": "sha256", "v3_priv_protocol": "aes",
		"secrets": map[string]any{"auth_password": "authpass1", "priv_password": "privpass1"},
	}, http.StatusCreated))
	if pduA.Port != 161 || strings.Join(pduB.SecretFieldsSet, ",") != "auth_password,priv_password" {
		t.Fatalf("pdus %+v %+v", pduA, pduB)
	}
	e.call(http.MethodPost, "/api/v1/energy/pdus", map[string]any{
		"name": "pdu a", "host": "10.0.0.22", "snmp_version": "v2c", "profile": "apc",
		"secrets": map[string]any{"community": "x"},
	}, http.StatusConflict)

	// Dual feed: one outlet on each PDU.
	s := decode[Source](t, e.call(http.MethodPut, "/api/v1/energy/servers/"+a, map[string]any{
		"type": "pdu", "outlets": []map[string]any{{"pdu_id": pduA.ID, "outlet": 3}, {"pdu_id": pduB.ID, "outlet": 3}},
	}, http.StatusOK))
	if len(s.Outlets) != 2 || s.Outlets[0].PDU.Name != "PDU A" {
		t.Fatalf("outlets %+v", s.Outlets)
	}
	e.call(http.MethodPut, "/api/v1/energy/servers/"+b, map[string]any{
		"type": "pdu", "outlets": []map[string]any{{"pdu_id": pduA.ID, "outlet": 3}},
	}, http.StatusConflict)
	got := decode[PDU](t, e.call(http.MethodGet, "/api/v1/energy/pdus/"+pduA.ID, nil, http.StatusOK))
	if len(got.Outlets) != 1 || got.Outlets[0].Asset.Name != "srv-a" {
		t.Fatalf("pdu outlets %+v", got.Outlets)
	}

	// Moving the PDU needs the community again; renaming does not.
	r = e.call(http.MethodPatch, "/api/v1/energy/pdus/"+pduA.ID, map[string]any{"host": "10.9.9.9"}, http.StatusUnprocessableEntity)
	if errorDetails(t, r)["secrets.community"] == "" {
		t.Fatalf("retarget: %s", r.Body)
	}
	e.call(http.MethodPatch, "/api/v1/energy/pdus/"+pduA.ID, map[string]any{"name": "PDU A1"}, http.StatusOK)

	e.call(http.MethodDelete, "/api/v1/energy/pdus/"+pduA.ID, nil, http.StatusConflict)
	e.call(http.MethodPut, "/api/v1/energy/servers/"+a, map[string]any{"type": "manual", "config": map[string]any{"watts": 1}}, http.StatusOK)
	e.call(http.MethodDelete, "/api/v1/energy/pdus/"+pduA.ID, nil, http.StatusNoContent)
}

func TestPermissions(t *testing.T) {
	e := newEnv(t)
	srv := e.asset("server", "srv", nil, nil)
	secret := authtest.InsertAPIToken(t, e.pool, e.me.User.ID, "api", []string{"energy:read"})
	reader := &authtest.Client{T: t, Handler: e.api, Bearer: secret}
	reader.Do(http.MethodGet, "/api/v1/energy/summary", nil).Expect(t, http.StatusOK)
	reader.Do(http.MethodPut, "/api/v1/energy/servers/"+srv,
		map[string]any{"type": "manual", "config": map[string]any{"watts": 1}}).Expect(t, http.StatusForbidden)
}
