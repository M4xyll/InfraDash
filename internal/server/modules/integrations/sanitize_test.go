package integrations

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/infradash/infradash/internal/server/apitypes"
)

func TestRedactor(t *testing.T) {
	red := newRedactor(map[string]string{
		"token":   "abcd-1234-efgh",
		"short":   "xy", // too short to be redacted safely
		"headers": "Authorization: Bearer verylongtoken99\nX-Api-Key: k3y-value",
	})
	in := "GET https://h/?t=abcd-1234-efgh failed; sent verylongtoken99 and k3y-value; xy kept"
	got := red.clean(in)
	for _, leak := range []string{"abcd-1234-efgh", "verylongtoken99", "k3y-value"} {
		if strings.Contains(got, leak) {
			t.Fatalf("%q leaked in %q", leak, got)
		}
	}
	if !strings.Contains(got, "xy kept") || !strings.Contains(got, redactedMarker) {
		t.Fatalf("unexpected redaction: %q", got)
	}
}

func TestPublicMessage(t *testing.T) {
	red := newRedactor(map[string]string{"k": "supersecret"})
	cases := []struct {
		err  error
		want string
	}{
		{errors.New("dial tcp: connection refused (key supersecret)"), "dial tcp: connection refused (key [REDACTED])"},
		{&publicError{msg: "Could not store node pve1", cause: errors.New("pq: deadlock")}, "Could not store node pve1"},
		{fmt.Errorf("wrap: %w", &pgconn.PgError{Message: "relation assets does not exist"}), "Internal error (see the server logs)"},
		{errRunnerPanic, "Internal error (see the server logs)"},
		{errors.New("line1\nline2\t\x00end"), "line1 line2 end"},
	}
	for _, c := range cases {
		if got := publicMessage(c.err, red); got != c.want {
			t.Errorf("publicMessage(%v) = %q, want %q", c.err, got, c.want)
		}
	}
	long := publicMessage(errors.New(strings.Repeat("é", 2*maxMessageLen)), red)
	if n := len([]rune(long)); n != maxMessageLen {
		t.Fatalf("message not truncated: %d runes", n)
	}
	if got := logText(&publicError{msg: "public", cause: errors.New("cause")}); got != "public: cause" {
		t.Fatalf("logText %q", got)
	}
}

func TestSanitizeResult(t *testing.T) {
	red := newRedactor(map[string]string{"k": "supersecret"})
	res := sanitizeResult(apitypes.OKMessage{OK: true, Message: "used supersecret", Details: map[string]any{
		"nested": map[string]any{"v": "supersecret"}, "list": []any{"supersecret", 1.0}, "n": 3.0,
		"typed": map[string]string{"k": "supersecret"}, "struct": struct{ S string }{"supersecret"},
	}}, red)
	if strings.Contains(fmt.Sprint(res), "supersecret") {
		t.Fatalf("secret leaked: %+v", res)
	}
	if res.Details["n"] != 3.0 {
		t.Fatalf("non-string details altered: %+v", res.Details)
	}
	if got := sanitizeResult(apitypes.OKMessage{OK: false}, red); got.Message != "Failed" {
		t.Fatalf("empty failure message: %q", got.Message)
	}
	if got := sanitizeResult(apitypes.OKMessage{OK: true}, red); got.Message != "OK" {
		t.Fatalf("empty success message: %q", got.Message)
	}
}
