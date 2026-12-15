package inventory

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/server/httpx"
)

func TestParseAssetFilter(t *testing.T) {
	id := "3F1C1A52-6F1E-4D7A-9A55-6F0C1B0E8A10"
	r := httptest.NewRequest("GET", "/assets?kind=vm&status=up&source=proxmox&sort=-status&parent_id=none&location_id="+id+
		"&tag=Prod&subtype=lxc&q=web&limit=10&offset=20", nil)
	f, err := parseAssetFilter(r)
	if err != nil {
		t.Fatal(err)
	}
	if f.Kind != "vm" || f.Status != "up" || f.Source != "proxmox" || f.Sort != "-status" || f.ParentID != filterNone ||
		f.LocationID != strings.ToLower(id) || f.Tag != "prod" || f.Subtype != "lxc" || f.Q != "web" ||
		f.Page.Limit != 10 || f.Page.Offset != 20 {
		t.Fatalf("unexpected filter %+v", f)
	}

	f, err = parseAssetFilter(httptest.NewRequest("GET", "/assets", nil))
	if err != nil || f.Sort != "name" || f.Page.Limit != httpx.DefaultLimit {
		t.Fatalf("defaults: %+v %v", f, err)
	}

	for _, q := range []string{"kind=router", "status=on", "source=x", "sort=hostname", "parent_id=abc",
		"location_id=1", "limit=0", "limit=501"} {
		if _, err := parseAssetFilter(httptest.NewRequest("GET", "/assets?"+q, nil)); err == nil {
			t.Errorf("%s accepted", q)
		}
	}
}

func TestBuildAssetWhere(t *testing.T) {
	where, args, pip := buildAssetWhere(assetFilter{})
	if where != "" || len(args) != 0 || pip {
		t.Fatalf("empty filter: %q %v %v", where, args, pip)
	}
	where, args, pip = buildAssetWhere(assetFilter{Kind: "vm", ParentID: filterNone, LocationID: filterNone, Tag: "t", Q: "10.0_%"})
	if !pip {
		t.Fatal("q must use the primary IP join")
	}
	for _, frag := range []string{"a.kind = $1", "a.parent_id IS NULL", "a.location_id IS NULL", "$2 = ANY (a.tags)",
		"a.name ILIKE $3", "pip.address LIKE $4", "$5 = ANY (a.tags)"} {
		if !strings.Contains(where, frag) {
			t.Errorf("where %q lacks %q", where, frag)
		}
	}
	if len(args) != 5 || args[2] != `%10.0\_\%%` || args[3] != `10.0\_\%%` {
		t.Fatalf("args = %#v", args)
	}
	for k := range assetSorts {
		found := false
		for _, s := range assetSortKeys {
			found = found || s == k
		}
		if !found {
			t.Errorf("sort %q missing from assetSortKeys", k)
		}
	}
}

func TestDecodeAttributes(t *testing.T) {
	got := decodeAttributes([]byte(`{"a":"x","n":3,"b":true}`))
	if got["a"] != "x" || got["n"] != "3" || got["b"] != "true" {
		t.Fatalf("got %v", got)
	}
	if m := decodeAttributes(nil); m == nil || len(m) != 0 {
		t.Fatalf("nil attributes = %#v", m)
	}
}
