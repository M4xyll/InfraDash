package inventory

import (
	"net/http"
	"testing"

	"github.com/infradash/infradash/internal/server/auth/authtest"
)

func TestLocationsCRUD(t *testing.T) {
	h := newHarness(t)
	c := h.admin

	// Create + exact JSON shape.
	res := c.Do(http.MethodPost, "/api/v1/locations", map[string]any{
		"name": " Paris DC ", "kind": "datacenter", "provider": "OVH", "city": "Paris", "country_code": "fr",
	}).Expect(t, http.StatusCreated)
	assertExactKeys(t, "location", res.Body, "id", "name", "kind", "provider", "address", "city",
		"country_code", "notes", "asset_count", "created_at", "updated_at")
	var paris Location
	res.JSON(t, &paris)
	if paris.Name != "Paris DC" || paris.CountryCode != "FR" || paris.AssetCount != 0 {
		t.Fatalf("created %+v", paris)
	}
	if authtest.CountAudit(t, h.pool, "location.create", true) != 1 {
		t.Fatal("location.create not audited")
	}

	// Validation and uniqueness (case-insensitive).
	r := c.Do(http.MethodPost, "/api/v1/locations", map[string]any{"name": "x", "kind": "garage"}).
		Expect(t, http.StatusUnprocessableEntity)
	if fieldError(t, r, "kind") == "" {
		t.Fatalf("kind error missing: %s", r.Body)
	}
	c.Do(http.MethodPost, "/api/v1/locations", map[string]any{"name": "paris dc", "kind": "homelab"}).
		Expect(t, http.StatusConflict)
	c.Do(http.MethodPost, "/api/v1/locations", map[string]any{"name": "Lab", "kind": "homelab", "bogus": 1}).
		Expect(t, http.StatusUnprocessableEntity)

	lab := h.createLocation("Home Lab")

	// asset_count counts servers and their (denormalised) children.
	srv := h.createAsset(map[string]any{"kind": "server", "name": "srv", "location_id": paris.ID})
	h.createAsset(map[string]any{"kind": "vm", "name": "vm", "parent_id": srv.ID})
	var got Location
	c.Do(http.MethodGet, "/api/v1/locations/"+paris.ID, nil).Expect(t, http.StatusOK).JSON(t, &got)
	if got.AssetCount != 2 {
		t.Fatalf("asset_count = %d, want 2", got.AssetCount)
	}

	// List: sorted by name, q filter, pagination.
	var list struct {
		Items  []Location `json:"items"`
		Total  int        `json:"total"`
		Limit  int        `json:"limit"`
		Offset int        `json:"offset"`
	}
	c.Do(http.MethodGet, "/api/v1/locations?limit=1", nil).Expect(t, http.StatusOK).JSON(t, &list)
	if list.Total != 2 || len(list.Items) != 1 || list.Items[0].ID != lab.ID || list.Limit != 1 {
		t.Fatalf("list = %+v", list)
	}
	c.Do(http.MethodGet, "/api/v1/locations?q=pari", nil).Expect(t, http.StatusOK).JSON(t, &list)
	if list.Total != 1 || list.Items[0].ID != paris.ID {
		t.Fatalf("q list = %+v", list)
	}

	// Patch: partial update, conflict on rename, 404.
	var patched Location
	c.Do(http.MethodPatch, "/api/v1/locations/"+paris.ID, map[string]any{"notes": "rack 12\nrow B"}).
		Expect(t, http.StatusOK).JSON(t, &patched)
	if patched.Notes != "rack 12\nrow B" || patched.Name != "Paris DC" || patched.City != "Paris" {
		t.Fatalf("patched %+v", patched)
	}
	c.Do(http.MethodPatch, "/api/v1/locations/"+lab.ID, map[string]any{"name": "PARIS DC"}).Expect(t, http.StatusConflict)
	c.Do(http.MethodPatch, "/api/v1/locations/00000000-0000-4000-8000-000000000000", map[string]any{"name": "x"}).
		Expect(t, http.StatusNotFound)
	c.Do(http.MethodGet, "/api/v1/locations/not-a-uuid", nil).Expect(t, http.StatusNotFound)

	// Delete: assets survive with location_id = null and are announced.
	h.drainEvents()
	c.Do(http.MethodDelete, "/api/v1/locations/"+paris.ID, nil).Expect(t, http.StatusNoContent)
	c.Do(http.MethodGet, "/api/v1/locations/"+paris.ID, nil).Expect(t, http.StatusNotFound)
	a := h.getAsset(srv.ID)
	if a.LocationID != nil || a.Location != nil {
		t.Fatalf("server still located: %+v", a.LocationID)
	}
	if n := len(h.drainEvents()); n != 2 {
		t.Fatalf("expected 2 asset.updated events after location delete, got %d", n)
	}
	if authtest.CountAudit(t, h.pool, "location.delete", true) != 1 || authtest.CountAudit(t, h.pool, "location.update", true) != 1 {
		t.Fatal("location update/delete not audited")
	}
}

func TestPermissions(t *testing.T) {
	h := newHarness(t)
	loc := h.createLocation("Paris")
	srv := h.createAsset(map[string]any{"kind": "server", "name": "srv"})
	viewer := h.viewer()

	reads := []string{"/api/v1/locations", "/api/v1/locations/" + loc.ID, "/api/v1/assets", "/api/v1/assets/" + srv.ID,
		"/api/v1/assets/tree", "/api/v1/assets/tags"}
	for _, p := range reads {
		viewer.Do(http.MethodGet, p, nil).Expect(t, http.StatusOK)
	}
	writes := []struct {
		method, path string
		body         any
	}{
		{http.MethodPost, "/api/v1/locations", map[string]any{"name": "x", "kind": "office"}},
		{http.MethodPatch, "/api/v1/locations/" + loc.ID, map[string]any{"name": "y"}},
		{http.MethodDelete, "/api/v1/locations/" + loc.ID, nil},
		{http.MethodPost, "/api/v1/assets", map[string]any{"kind": "server", "name": "x"}},
		{http.MethodPatch, "/api/v1/assets/" + srv.ID, map[string]any{"name": "y"}},
		{http.MethodDelete, "/api/v1/assets/" + srv.ID, nil},
	}
	for _, w := range writes {
		viewer.Do(w.method, w.path, w.body).Expect(t, http.StatusForbidden)
	}

	// Scoped API token: assets:read only.
	tok := authtest.InsertAPIToken(t, h.pool, h.me.User.ID, "api", []string{"assets:read"})
	api := &authtest.Client{T: t, Handler: h.h, Bearer: tok}
	api.Do(http.MethodGet, "/api/v1/assets", nil).Expect(t, http.StatusOK)
	api.Do(http.MethodPost, "/api/v1/assets", map[string]any{"kind": "server", "name": "x"}).Expect(t, http.StatusForbidden)

	// Anonymous.
	authtest.NewClient(t, h.h).Do(http.MethodGet, "/api/v1/assets", nil).Expect(t, http.StatusUnauthorized)

	// Cookie session without CSRF token.
	noCSRF := &authtest.Client{T: t, Handler: h.h, Cookie: h.admin.Cookie}
	r := noCSRF.Do(http.MethodPost, "/api/v1/locations", map[string]any{"name": "z", "kind": "office"})
	if r.Status != http.StatusForbidden {
		t.Fatalf("missing CSRF accepted: %d %s", r.Status, r.Body)
	}
	var n int
	h.scalar(&n, `SELECT count(*) FROM locations`)
	if n != 1 {
		t.Fatalf("locations = %d", n)
	}
}
