package settingsapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

type fakeStore struct {
	values  map[string]any
	updates []map[string]json.RawMessage
}

func (f *fakeStore) All() map[string]any { return f.values }
func (f *fakeStore) Public() map[string]any {
	return map[string]any{"instance.name": f.values["instance.name"]}
}
func (f *fakeStore) Update(_ context.Context, patch map[string]json.RawMessage) (map[string]any, error) {
	for k, raw := range patch {
		if k != "instance.name" {
			return nil, httpx.FieldError(k, "is not a known setting")
		}
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, httpx.FieldError(k, "must be a string")
		}
		f.values[k] = s
	}
	f.updates = append(f.updates, patch)
	return f.values, nil
}

type fakeAudit struct{ entries []audit.Entry }

func (f *fakeAudit) Log(_ context.Context, e audit.Entry) { f.entries = append(f.entries, e) }

func setup(perms ...string) (http.Handler, *fakeStore, *fakeAudit) {
	st := &fakeStore{values: map[string]any{"instance.name": "InfraDash", "security.require_2fa": false}}
	au := &fakeAudit{}
	m := newModule(st, au, slog.New(slog.NewTextHandler(io.Discard, nil)))
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			p := &identity.Principal{UserID: "u1", Username: "alice", Permissions: perms, AuthMethod: identity.MethodSession}
			next.ServeHTTP(w, req.WithContext(identity.WithPrincipal(req.Context(), p)))
		})
	})
	m.RegisterRoutes(r)
	return r, st, au
}

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestPermissions(t *testing.T) {
	h, _, _ := setup() // authenticated, no permissions
	if rec := do(h, http.MethodGet, "/settings", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("GET /settings without settings:read = %d", rec.Code)
	}
	if rec := do(h, http.MethodPatch, "/settings", `{"instance.name":"x"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("PATCH without settings:write = %d", rec.Code)
	}
	rec := do(h, http.MethodGet, "/settings/public", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"instance.name":"InfraDash"`) {
		t.Fatalf("GET /settings/public = %d %s", rec.Code, rec.Body.String())
	}
}

func TestGetAll(t *testing.T) {
	h, _, _ := setup(identity.PermSettingsRead)
	rec := do(h, http.MethodGet, "/settings", "")
	var got map[string]any
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || len(got) != 2 {
		t.Fatalf("GET /settings = %d %s", rec.Code, rec.Body.String())
	}
}

func TestPatchAuditsKeysOnly(t *testing.T) {
	h, st, au := setup(identity.PermSettingsWrite)
	rec := do(h, http.MethodPatch, "/settings", `{"instance.name":"Homelab"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"instance.name":"Homelab"`) {
		t.Fatalf("PATCH = %d %s", rec.Code, rec.Body.String())
	}
	if len(st.updates) != 1 || len(au.entries) != 1 {
		t.Fatalf("updates=%d audits=%d", len(st.updates), len(au.entries))
	}
	e := au.entries[0]
	if e.Action != "settings.update" || !reflect.DeepEqual(e.Metadata["keys"], []string{"instance.name"}) {
		t.Fatalf("unexpected audit entry %+v", e)
	}
	if strings.Contains(strings.ToLower(fmtAny(e.Metadata)), "homelab") {
		t.Fatal("audit metadata must not contain values")
	}
}

func TestPatchValidationAndEmpty(t *testing.T) {
	h, st, au := setup(identity.PermSettingsWrite)
	if rec := do(h, http.MethodPatch, "/settings", `{"nope":1}`); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown key = %d", rec.Code)
	}
	if rec := do(h, http.MethodPatch, "/settings", `[1]`); rec.Code != http.StatusBadRequest {
		t.Fatalf("array body = %d", rec.Code)
	}
	if rec := do(h, http.MethodPatch, "/settings", ``); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty body = %d", rec.Code)
	}
	if rec := do(h, http.MethodPatch, "/settings", `{}`); rec.Code != http.StatusOK {
		t.Fatalf("empty patch = %d", rec.Code)
	}
	if len(st.updates) != 0 || len(au.entries) != 0 {
		t.Fatalf("no update/audit expected, got %d/%d", len(st.updates), len(au.entries))
	}
}

func TestChangedKeysSorted(t *testing.T) {
	got := changedKeys(map[string]json.RawMessage{"b": nil, "a": nil, "c": nil})
	if !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Fatalf("changedKeys = %v", got)
	}
}

func fmtAny(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
