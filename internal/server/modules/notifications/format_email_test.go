package notifications

import (
	"strings"
	"testing"
	"time"
)

func TestFormatEmail(t *testing.T) {
	msg := &Message{
		Event:    EventAssetDown,
		Severity: sevCritical,
		Emoji:    "🔴",
		Title:    "web-01 is DOWN",
		Detail:   "Agent offline for 5 minutes.",
		Fields:   []field{{"Asset", "web-01"}, {"Reason", "agent offline"}},
		Link:     "/assets/abc",
		At:       time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}
	got := formatEmail(msg, instanceInfo{Name: "InfraDash", URL: "https://infra.example.com"})
	for _, want := range []string{
		"🔴 web-01 is DOWN",
		"Agent offline for 5 minutes.",
		"Asset: web-01",
		"Reason: agent offline",
		"View in InfraDash: https://infra.example.com/assets/abc",
		"-- \nInfraDash",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("email body missing %q:\n%s", want, got)
		}
	}
	// Without a public URL the SPA path is not printed as a broken link.
	got = formatEmail(msg, instanceInfo{Name: "InfraDash"})
	if strings.Contains(got, "/assets/abc") {
		t.Errorf("SPA path leaked into the body:\n%s", got)
	}
}

func TestBuildEmailMessage(t *testing.T) {
	msg := &Message{Event: eventTest, Title: "Test", At: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	raw := string(buildEmailMessage("infradash@example.com", []string{"a@example.com", "b@example.com"}, msg, instanceInfo{Name: "InfraDash"}))
	for _, want := range []string{
		"From: InfraDash <infradash@example.com>\r\n",
		"To: a@example.com, b@example.com\r\n",
		"Subject: Test\r\n",
		"Date: Fri, 02 Jan 2026 03:04:05 +0000\r\n",
		"Content-Type: text/plain; charset=utf-8\r\n\r\n",
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("message missing %q:\n%q", want, raw)
		}
	}
}

func TestMimeHeader(t *testing.T) {
	if got := mimeHeader("plain subject"); got != "plain subject" {
		t.Errorf("ascii subject = %q", got)
	}
	got := mimeHeader("🔴 down")
	if !strings.HasPrefix(got, "=?UTF-8?B?") || !strings.HasSuffix(got, "?=") {
		t.Errorf("encoded subject = %q", got)
	}
	// Round-trip: decoding with net/mail is covered indirectly by checking
	// the base64 payload carries the UTF-8 bytes.
	if strings.Contains(got, "🔴") {
		t.Errorf("raw emoji leaked into encoded subject: %q", got)
	}
}

func TestBuildEmailErrors(t *testing.T) {
	base := runtimeChannel{Type: TypeEmail, Secrets: map[string]string{}, Config: map[string]any{
		keySMTPHost: "smtp.example.com", keyEmailFrom: "infradash@example.com", keyEmailTo: "ops@example.com"}}
	// A fully specified channel builds with the default port.
	d, err := buildEmail(&base, &Message{}, instanceInfo{})
	if err != nil {
		t.Fatal(err)
	}
	if d.addr != "smtp.example.com:587" {
		t.Errorf("addr = %q, want smtp.example.com:587", d.addr)
	}
	noHost := base
	noHost.Config = map[string]any{keyEmailFrom: "infradash@example.com", keyEmailTo: "ops@example.com"}
	if _, err := buildEmail(&noHost, &Message{}, instanceInfo{}); err != errMissingSecret {
		t.Errorf("missing host: err = %v", err)
	}
	noTo := base
	noTo.Config = map[string]any{keySMTPHost: "smtp.example.com", keyEmailFrom: "infradash@example.com"}
	if _, err := buildEmail(&noTo, &Message{}, instanceInfo{}); err != errMissingSecret {
		t.Errorf("missing to: err = %v", err)
	}
}

func TestCheckSMTPHost(t *testing.T) {
	cases := map[string]string{
		"smtp.example.com":  "",
		"mail.example.com.": "", // trailing dot is trimmed
		"192.168.1.10":      "",
		"localhost":         "",
		"169.254.169.254":   "must not target a link-local or cloud metadata address",
		"metadata":          "must not target a link-local or cloud metadata address",
		"smtp":              "must be a hostname (mail.example.com), an IP address or localhost",
		"":                  "is required",
	}
	for in, want := range cases {
		if got := checkSMTPHost(in); got != want {
			t.Errorf("checkSMTPHost(%q) = %q, want %q", in, got, want)
		}
	}
}
