package inventory

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/infradash/infradash/internal/server/httpx"
)

// maxSubtypeFilterLength bounds the subtype query parameter.
const maxSubtypeFilterLength = 32

// parseAssetFilter reads and validates the GET /assets query parameters.
func parseAssetFilter(r *http.Request) (assetFilter, error) {
	var f assetFilter
	var err error
	q := r.URL.Query()
	v := httpx.NewValidator()

	if f.Kind, err = httpx.QueryEnum(r, "kind", assetKinds...); err != nil {
		return f, err
	}
	if f.Status, err = httpx.QueryEnum(r, "status", assetStatuses...); err != nil {
		return f, err
	}
	if f.Source, err = httpx.QueryEnum(r, "source", assetSources...); err != nil {
		return f, err
	}
	if f.Sort, err = httpx.QueryEnum(r, "sort", assetSortKeys...); err != nil {
		return f, err
	}
	if f.Sort == "" {
		f.Sort = "name"
	}
	f.Subtype = strings.TrimSpace(q.Get("subtype"))
	v.MaxLen("subtype", f.Subtype, maxSubtypeFilterLength)
	f.Tag = strings.ToLower(strings.TrimSpace(q.Get("tag")))
	v.MaxLen("tag", f.Tag, 48)
	f.ParentID = parseRefFilter(v, "parent_id", q.Get("parent_id"))
	f.LocationID = parseRefFilter(v, "location_id", q.Get("location_id"))
	f.Q = httpx.QuerySearch(r)
	if err := v.Err(); err != nil {
		return f, err
	}
	f.Page, err = httpx.ParsePage(r)
	return f, err
}

// parseRefFilter accepts "", "none" or a UUID (normalised).
func parseRefFilter(v *httpx.Validator, field, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == filterNone {
		return raw
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		v.Add(field, `must be a valid UUID or "none"`)
		return ""
	}
	return id.String()
}
