package views

import (
	"net/url"
	"testing"

	"github.com/infradash/infradash/internal/server/identity"
)

func TestEscapeLike(t *testing.T) {
	cases := map[string]string{`web`: `web`, `50%`: `50\%`, `a_b`: `a\_b`, `c:\x`: `c:\\x`}
	for in, want := range cases {
		if got := escapeLike(in); got != want {
			t.Errorf("escapeLike(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseSearchQuery(t *testing.T) {
	scope := searchScope{Assets: true}
	q, err := parseSearchQuery(url.Values{"q": {"  Web_01 "}}, scope)
	if err != nil {
		t.Fatal(err)
	}
	if q.Term != "web_01" || q.Prefix != `web\_01%` || q.Contains != `%web\_01%` || q.Limit != searchDefaultLimit {
		t.Fatalf("query %+v", q)
	}
	if q, err := parseSearchQuery(url.Values{"q": {"ab"}, "limit": {"25"}}, scope); err != nil || q.Limit != 25 {
		t.Fatalf("limit 25: %v %+v", err, q)
	}
	for name, values := range map[string]url.Values{
		"missing q":   {},
		"short q":     {"q": {" a "}},
		"limit zero":  {"q": {"ab"}, "limit": {"0"}},
		"limit 26":    {"q": {"ab"}, "limit": {"26"}},
		"limit text":  {"q": {"ab"}, "limit": {"ten"}},
		"control chr": {"q": {"a\x00b"}},
	} {
		if _, err := parseSearchQuery(values, scope); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestScopeFor(t *testing.T) {
	viewerLike := &identity.Principal{Permissions: []string{identity.PermIPAMRead, identity.PermMonitoringRead}}
	if s := scopeFor(viewerLike); s.Assets || !s.IPAM || s.BackupTargets || !s.Monitors {
		t.Fatalf("scope %+v", s)
	}
	if s := scopeFor(&identity.Principal{Permissions: []string{identity.PermAll}}); s != (searchScope{true, true, true, true}) {
		t.Fatalf("admin scope %+v", s)
	}
	kiosk := &identity.Principal{Permissions: []string{identity.PermOverviewRead}}
	if s := scopeFor(kiosk); !s.empty() {
		t.Fatalf("kiosk scope %+v", s)
	}
	if s := scopeFor(nil); !s.empty() {
		t.Fatal("nil principal must not search anything")
	}
}

func TestMergeHits(t *testing.T) {
	hit := func(typ, id string, rank int) searchHit {
		return searchHit{Result: SearchResult{Type: typ, ID: id}, Rank: rank}
	}
	hits := []searchHit{
		hit(resultAsset, "a-contains", rankContains),
		hit(resultAsset, "a-prefix", rankPrefix),
		hit(resultMonitor, "m-exact", rankExact),
		hit(resultSubnet, "s-prefix", rankPrefix),
		hit(resultAsset, "a-exact", rankExact),
	}
	got := mergeHits(hits, 4)
	want := []string{"a-exact", "m-exact", "a-prefix", "s-prefix"}
	if len(got) != len(want) {
		t.Fatalf("got %d results", len(got))
	}
	for i, id := range want {
		if got[i].ID != id {
			t.Fatalf("position %d: got %s, want %s (%+v)", i, got[i].ID, id, got)
		}
	}
	if out := mergeHits(nil, 10); out == nil || len(out) != 0 {
		t.Fatal("empty merge must be an empty, non-nil list")
	}
}

func TestIPURL(t *testing.T) {
	asset, subnet := ptr("a1"), ptr("s1")
	cases := []struct {
		asset, subnet *string
		canRead       bool
		want          string
	}{
		{asset, subnet, true, "/assets/a1"},
		{asset, subnet, false, "/ipam/subnets/s1"},
		{nil, subnet, true, "/ipam/subnets/s1"},
		{nil, nil, true, "/ipam"},
	}
	for _, c := range cases {
		if got := ipURL(c.asset, c.subnet, c.canRead); got != c.want {
			t.Errorf("ipURL = %s, want %s", got, c.want)
		}
	}
}

func TestLooksLikeIPPrefix(t *testing.T) {
	for s, want := range map[string]bool{"10.0": true, "2001:db8": true, "fe80::": true, "web": false, "": false, "10.0.0.1/24": false} {
		if got := looksLikeIPPrefix(s); got != want {
			t.Errorf("looksLikeIPPrefix(%q) = %v", s, got)
		}
	}
}
