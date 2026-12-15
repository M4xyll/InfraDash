package auditlog

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

func TestFilterWhere(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(24 * time.Hour)
	ok := false
	f := Filter{ActorType: "user", ActorID: "u1", Action: "auth.*", TargetType: "user", TargetID: "t1",
		Success: &ok, From: &from, To: &to}
	where, args := f.where()
	want := ` WHERE actor_type = $1 AND actor_id = $2 AND action LIKE $3 ESCAPE '\' AND target_type = $4` +
		` AND target_id = $5 AND success = $6 AND occurred_at >= $7 AND occurred_at <= $8`
	if where != want {
		t.Fatalf("where = %q", where)
	}
	if !reflect.DeepEqual(args, []any{"user", "u1", "auth.%", "user", "t1", false, from, to}) {
		t.Fatalf("args = %v", args)
	}
	if where, args := (Filter{}).where(); where != "" || args != nil {
		t.Fatalf("empty filter: %q %v", where, args)
	}
	where, args = (Filter{Action: "user.create"}).where()
	if where != " WHERE action = $1" || args[0] != "user.create" {
		t.Fatalf("exact action: %q %v", where, args)
	}
	_, args = (Filter{Action: "50%_x*"}).where()
	if args[0] != `50\%\_x%` {
		t.Fatalf("LIKE metacharacters not escaped: %v", args[0])
	}
}

func TestParseFilter(t *testing.T) {
	req := func(q string) *http.Request { return httptest.NewRequest(http.MethodGet, "/api/v1/audit?"+q, nil) }
	f, err := parseFilter(req("actor_type=api_token&action=+token.create+&success=false&from=2026-01-01T00:00:00Z&to=2026-01-02T00:00:00%2B02:00"))
	if err != nil {
		t.Fatal(err)
	}
	if f.ActorType != "api_token" || f.Action != "token.create" || f.Success == nil || *f.Success ||
		f.From == nil || f.To == nil || f.To.Location() != time.UTC || f.To.Hour() != 22 {
		t.Fatalf("parsed %+v", f)
	}
	for _, q := range []string{
		"actor_type=root",
		"success=maybe",
		"from=yesterday",
		"from=2026-01-02T00:00:00Z&to=2026-01-01T00:00:00Z",
		"action=%00",
	} {
		if _, err := parseFilter(req(q)); err == nil {
			t.Errorf("query %q accepted", q)
		}
	}
}

func TestRetentionDays(t *testing.T) {
	for in, want := range map[int64]int64{0: 30, 29: 30, 30: 30, 365: 365, 3650: 3650, 99999: 3650} {
		if got := retentionDays(in); got != want {
			t.Errorf("retentionDays(%d) = %d, want %d", in, got, want)
		}
	}
}
