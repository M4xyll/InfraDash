package views_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/server/auth/authtest"
	"github.com/infradash/infradash/internal/server/identity"
	"github.com/infradash/infradash/internal/server/modules/views"
)

func layoutBody(name string, isDefault bool) map[string]any {
	return map[string]any{
		"name": name, "is_default": isDefault,
		"positions": map[string]any{"internet": map[string]float64{"x": 0, "y": -100.5}},
		"viewport":  map[string]float64{"x": 1, "y": 2, "zoom": 1.25},
		"options":   map[string]any{"direction": "DOWN", "show_containers": true},
	}
}

func listLayouts(t *testing.T, c *authtest.Client) []views.TopologyLayout {
	t.Helper()
	var out struct {
		Items []views.TopologyLayout `json:"items"`
	}
	c.Do(http.MethodGet, "/api/v1/topology/layouts", nil).Expect(t, http.StatusOK).JSON(t, &out)
	return out.Items
}

func defaults(items []views.TopologyLayout) []string {
	var out []string
	for _, l := range items {
		if l.IsDefault {
			out = append(out, l.Name)
		}
	}
	return out
}

func TestLayoutsCRUDAndDefaultInvariant(t *testing.T) {
	h := newHarness(t)
	a := h.admin

	res := a.Do(http.MethodGet, "/api/v1/topology/layouts", nil).Expect(t, http.StatusOK)
	if strings.TrimSpace(string(res.Body)) != `{"items":[]}` {
		t.Fatalf("empty list: %s", res.Body)
	}

	// The first layout becomes the default even when not requested.
	var first views.TopologyLayout
	res = a.Do(http.MethodPost, "/api/v1/topology/layouts", layoutBody("Main", false)).Expect(t, http.StatusCreated)
	res.JSON(t, &first)
	assertExactKeys(t, "TopologyLayout", res.Body, "id", "name", "is_default", "positions", "viewport", "options",
		"updated_at", "created_at")
	if !first.IsDefault || first.Name != "Main" || first.Viewport.Zoom != 1.25 {
		t.Fatalf("first layout %+v", first)
	}
	if !jsonEqual(first.Positions, `{"internet":{"x":0,"y":-100.5}}`) {
		t.Fatalf("positions %s", first.Positions)
	}
	if !jsonEqual(first.Options, `{"direction":"DOWN","show_containers":true}`) {
		t.Fatalf("options %s", first.Options)
	}

	// A second, non-default layout leaves the default alone.
	var second views.TopologyLayout
	a.Do(http.MethodPost, "/api/v1/topology/layouts", layoutBody("Wall", false)).Expect(t, http.StatusCreated).JSON(t, &second)
	if second.IsDefault {
		t.Fatal("second layout must not steal the default")
	}
	// Marking it default unsets the first one.
	a.Do(http.MethodPut, "/api/v1/topology/layouts/"+second.ID, layoutBody("Wall", true)).Expect(t, http.StatusOK).JSON(t, &second)
	items := listLayouts(t, a)
	if d := defaults(items); len(d) != 1 || d[0] != "Wall" || items[0].Name != "Wall" {
		t.Fatalf("defaults %v (default listed first: %s)", d, items[0].Name)
	}

	// PUT is a full replace: options omitted -> {}, positions replaced.
	body := layoutBody("Wall TV", true)
	delete(body, "options")
	body["positions"] = map[string]any{}
	var replaced views.TopologyLayout
	a.Do(http.MethodPut, "/api/v1/topology/layouts/"+second.ID, body).Expect(t, http.StatusOK).JSON(t, &replaced)
	if replaced.Name != "Wall TV" || !jsonEqual(replaced.Options, `{}`) || !jsonEqual(replaced.Positions, `{}`) ||
		replaced.UpdatedAt.Before(second.UpdatedAt) {
		t.Fatalf("replaced %+v", replaced)
	}

	// Un-marking the default promotes the other layout.
	a.Do(http.MethodPut, "/api/v1/topology/layouts/"+second.ID, layoutBody("Wall TV", false)).Expect(t, http.StatusOK)
	if d := defaults(listLayouts(t, a)); len(d) != 1 || d[0] != "Main" {
		t.Fatalf("after unset: defaults %v", d)
	}

	// Deleting the default promotes the remaining layout.
	a.Do(http.MethodDelete, "/api/v1/topology/layouts/"+first.ID, nil).Expect(t, http.StatusNoContent)
	a.Do(http.MethodGet, "/api/v1/topology/layouts/"+first.ID, nil).Expect(t, http.StatusNotFound)
	a.Do(http.MethodDelete, "/api/v1/topology/layouts/"+first.ID, nil).Expect(t, http.StatusNotFound)
	var only views.TopologyLayout
	a.Do(http.MethodGet, "/api/v1/topology/layouts/"+second.ID, nil).Expect(t, http.StatusOK).JSON(t, &only)
	if !only.IsDefault {
		t.Fatal("the last layout must be the default")
	}
	// The sole layout stays default even when asked otherwise.
	a.Do(http.MethodPut, "/api/v1/topology/layouts/"+second.ID, layoutBody("Wall TV", false)).Expect(t, http.StatusOK).JSON(t, &only)
	if !only.IsDefault {
		t.Fatal("the sole layout must remain the default")
	}

	for action, n := range map[string]int{"topology.layout.create": 2, "topology.layout.update": 4, "topology.layout.delete": 1} {
		if got := authtest.CountAudit(t, h.pool, action, true); got != n {
			t.Errorf("%s audited %d times, want %d", action, got, n)
		}
	}
}

func TestLayoutsErrors(t *testing.T) {
	h := newHarness(t)
	a := h.admin
	var l views.TopologyLayout
	a.Do(http.MethodPost, "/api/v1/topology/layouts", layoutBody("Main", true)).Expect(t, http.StatusCreated).JSON(t, &l)

	if r := a.Do(http.MethodPost, "/api/v1/topology/layouts", layoutBody("MAIN", false)); r.Status != http.StatusConflict {
		t.Fatalf("duplicate name: %d %s", r.Status, r.Body)
	}
	var other views.TopologyLayout
	a.Do(http.MethodPost, "/api/v1/topology/layouts", layoutBody("Other", false)).Expect(t, http.StatusCreated).JSON(t, &other)
	if r := a.Do(http.MethodPut, "/api/v1/topology/layouts/"+other.ID, layoutBody("main", false)); r.Status != http.StatusConflict {
		t.Fatalf("rename onto existing name: %d %s", r.Status, r.Body)
	}

	bad := layoutBody("x", false)
	bad["viewport"] = map[string]float64{"x": 0, "y": 0, "zoom": 0}
	if r := a.Do(http.MethodPost, "/api/v1/topology/layouts", bad); r.Status != 422 || r.ErrorCode() != "validation_failed" {
		t.Fatalf("zero zoom: %d %s", r.Status, r.Body)
	}
	if r := a.Do(http.MethodPost, "/api/v1/topology/layouts", map[string]any{"name": "x", "positions": map[string]any{},
		"viewport": map[string]float64{"x": 0, "y": 0, "zoom": 1}, "extra": 1}); r.Status != 422 {
		t.Fatalf("unknown field: %d %s", r.Status, r.Body)
	}
	if r := a.Do(http.MethodPut, "/api/v1/topology/layouts/"+other.ID, `{"name":"x","positions":{"a":{"x":"1","y":2}},"viewport":{"x":0,"y":0,"zoom":1}}`); r.Status != 422 {
		t.Fatalf("string coordinate: %d %s", r.Status, r.Body)
	}
	a.Do(http.MethodPut, "/api/v1/topology/layouts/00000000-0000-4000-8000-000000000000", layoutBody("Ghost", false)).
		Expect(t, http.StatusNotFound)
	a.Do(http.MethodGet, "/api/v1/topology/layouts/not-a-uuid", nil).Expect(t, http.StatusNotFound)

	// 10 000 positions with long keys exceed 1 MiB and are still accepted.
	big := layoutBody("Big", false)
	positions := make(map[string]any, 10_000)
	for i := range 10_000 {
		positions[fmt.Sprintf("%s:%090d", "server", i)] = map[string]float64{"x": float64(i) * 1.5, "y": -float64(i)}
	}
	big["positions"] = positions
	var created views.TopologyLayout
	a.Do(http.MethodPost, "/api/v1/topology/layouts", big).Expect(t, http.StatusCreated).JSON(t, &created)
	var decoded map[string]views.Position
	if err := json.Unmarshal(created.Positions, &decoded); err != nil || len(decoded) != 10_000 {
		t.Fatalf("big layout positions: %d %v", len(decoded), err)
	}
	positions["server:one-too-many"] = map[string]float64{"x": 1, "y": 1}
	if r := a.Do(http.MethodPost, "/api/v1/topology/layouts", big); r.Status != 422 {
		t.Fatalf("10 001 positions: %d", r.Status)
	}
	if authtest.CountAudit(t, h.pool, "topology.layout.create", true) != 3 {
		t.Fatal("failed creations must not be audited")
	}
}

func TestLayoutsPermissions(t *testing.T) {
	h := newHarness(t)
	var l views.TopologyLayout
	h.admin.Do(http.MethodPost, "/api/v1/topology/layouts", layoutBody("Main", true)).Expect(t, http.StatusCreated).JSON(t, &l)

	viewer := h.viewer()
	if got := listLayouts(t, viewer); len(got) != 1 {
		t.Fatalf("viewer list %v", got)
	}
	viewer.Do(http.MethodGet, "/api/v1/topology/layouts/"+l.ID, nil).Expect(t, http.StatusOK)
	viewer.Do(http.MethodPost, "/api/v1/topology/layouts", layoutBody("Mine", false)).Expect(t, http.StatusForbidden)
	viewer.Do(http.MethodPut, "/api/v1/topology/layouts/"+l.ID, layoutBody("Main", true)).Expect(t, http.StatusForbidden)
	viewer.Do(http.MethodDelete, "/api/v1/topology/layouts/"+l.ID, nil).Expect(t, http.StatusForbidden)

	kiosk := h.tokenClient("kiosk", identity.PermOverviewRead)
	kiosk.Do(http.MethodGet, "/api/v1/topology/layouts", nil).Expect(t, http.StatusForbidden)

	writer := h.tokenClient("api", identity.PermTopologyRead, identity.PermTopologyWrite)
	writer.Do(http.MethodPost, "/api/v1/topology/layouts", layoutBody("Token", false)).Expect(t, http.StatusCreated)

	anon := authtest.NewClient(t, h.h)
	anon.Do(http.MethodGet, "/api/v1/topology/layouts", nil).Expect(t, http.StatusUnauthorized)

	// A cookie session without the CSRF header is refused.
	noCSRF := &authtest.Client{T: t, Handler: h.h, Cookie: h.admin.Cookie}
	if r := noCSRF.Do(http.MethodPost, "/api/v1/topology/layouts", layoutBody("NoCSRF", false)); r.Status != http.StatusForbidden {
		t.Fatalf("missing CSRF: %d", r.Status)
	}
}

// jsonEqual compares JSON documents semantically.
func jsonEqual(raw json.RawMessage, want string) bool {
	var a, b any
	if json.Unmarshal(raw, &a) != nil || json.Unmarshal([]byte(want), &b) != nil {
		return false
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}
