package notifications

import (
	"net/netip"
	"reflect"
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/server/httpx"
)

const (
	validDiscordURL = "https://discord.com/api/webhooks/123456789012345678/abcdefghijklmnopqrstuvwxyz_ABCDEF-012345"
	validSlackURL   = "https://hooks.slack.com/services/T0001ABCDEFGH/B0002EFGHIJKL/MNOPQRSTUVWXYZABCDEFGHIJKL"
	validBotToken   = "123456789:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaw0"
)

// errorsOf returns the field errors recorded by fn.
func errorsOf(t *testing.T, fn func(v *httpx.Validator)) map[string]string {
	t.Helper()
	v := httpx.NewValidator()
	fn(v)
	err := v.Err()
	if err == nil {
		return map[string]string{}
	}
	e, ok := httpx.AsError(err)
	if !ok {
		t.Fatalf("unexpected error type %T", err)
	}
	return e.Details
}

func TestCheckSecretValue(t *testing.T) {
	cases := []struct {
		typ, key, val string
		ok            bool
	}{
		{TypeWebhook, keyURL, "https://hooks.example.com/infradash", true},
		{TypeWebhook, keyURL, "http://192.168.1.20:5678/webhook/abc", true}, // LAN receivers are fine
		{TypeWebhook, keyURL, "http://localhost:8080/hook", true},
		{TypeWebhook, keyURL, "ftp://example.com/x", false},
		{TypeWebhook, keyURL, "/relative/path", false},
		{TypeWebhook, keyURL, "https://user:pass@example.com/x", false},
		{TypeWebhook, keyURL, "http://169.254.169.254/latest/meta-data", false},
		{TypeWebhook, keyURL, "http://[fe80::1]/x", false},
		{TypeWebhook, keyURL, "http://[::ffff:169.254.169.254]/x", false},
		{TypeWebhook, keyURL, "http://metadata.google.internal/computeMetadata/v1", false},
		{TypeWebhook, keyURL, "http://100.100.100.200/latest", false},
		{TypeWebhook, keyURL, "http://0.0.0.0:8080/", false},
		{TypeWebhook, keyURL, "https://exa mple.com/x", false},
		{TypeWebhook, keyURL, "https://example.com/" + strings.Repeat("a", 2100), false},
		{TypeWebhook, keySigningSecret, "0123456789abcdef", true},
		{TypeWebhook, keySigningSecret, "short", false},
		{TypeWebhook, keySigningSecret, "0123456789abcdef\x00", false},
		{TypeDiscord, keyWebhookURL, validDiscordURL, true},
		{TypeDiscord, keyWebhookURL, "https://discordapp.com/api/webhooks/123456789012345678/abcdefghijklmnopqrstuvwxyz", true},
		{TypeDiscord, keyWebhookURL, "https://ptb.discord.com/api/v10/webhooks/123456789012345678/abcdefghijklmnopqrstuvwxyz", true},
		{TypeDiscord, keyWebhookURL, validDiscordURL + "?thread_id=42", true},
		{TypeDiscord, keyWebhookURL, "http://discord.com/api/webhooks/123456789012345678/abcdefghijklmnopqrstuvwxyz", false},
		{TypeDiscord, keyWebhookURL, "https://discord.com.evil.example/api/webhooks/123456789012345678/abcdefghijklmnopqrstuvwxyz", false},
		{TypeDiscord, keyWebhookURL, "https://evil.example/api/webhooks/123456789012345678/abcdefghijklmnopqrstuvwxyz", false},
		{TypeDiscord, keyWebhookURL, "https://discord.com:8443/api/webhooks/123456789012345678/abcdefghijklmnopqrstuvwxyz", false},
		{TypeDiscord, keyWebhookURL, "https://discord.com/api/channels/123", false},
		{TypeSlack, keyWebhookURL, validSlackURL, true},
		{TypeSlack, keyWebhookURL, "https://hooks.slack.com/workflows/T0001/A0002/123/abc", false},
		{TypeSlack, keyWebhookURL, "https://hooks.slack.com.evil.example/services/T0001ABCDEFGH/B0002EFGHIJKL/MNOPQRSTUVWXYZABCDEFGHIJKL", false},
		{TypeSlack, keyWebhookURL, "http://hooks.slack.com/services/T0001ABCDEFGH/B0002EFGHIJKL/MNOPQRSTUVWXYZABCDEFGHIJKL", false},
		{TypeTelegram, keyBotToken, validBotToken, true},
		{TypeTelegram, keyBotToken, "987654321", false},
		{TypeTelegram, keyBotToken, "abc:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaw0", false},
		{TypeTelegram, keyBotToken, "123456789:short", false},
	}
	for _, c := range cases {
		msg := checkSecretValue(c.typ, c.key, c.val)
		if (msg == "") != c.ok {
			t.Errorf("%s %s %q: got %q, want ok=%v", c.typ, c.key, truncate(c.val, 80), msg, c.ok)
		}
		if msg != "" && strings.Contains(msg, c.val) {
			t.Errorf("error message must not echo the secret: %q", msg)
		}
	}
}

func TestNormalizeChatID(t *testing.T) {
	cases := []struct {
		in   any
		want string
		ok   bool
	}{
		{"123456789", "123456789", true},
		{"-1001234567890", "-1001234567890", true},
		{" @my_channel ", "@my_channel", true},
		{float64(-1001234567890), "-1001234567890", true},
		{float64(42), "42", true},
		{float64(1.5), "", false},
		{"@ab", "", false},
		{"my_channel", "", false},
		{"12a", "", false},
		{true, "", false},
		{nil, "", false},
	}
	for _, c := range cases {
		got, ok := normalizeChatID(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("normalizeChatID(%v) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestNormalizeEvents(t *testing.T) {
	var got []string
	errs := errorsOf(t, func(v *httpx.Validator) {
		got = normalizeEvents(v, []string{EventBackupFailed, EventAssetDown, EventAssetDown, EventMonitorUp})
	})
	if len(errs) != 0 {
		t.Fatalf("unexpected errors %v", errs)
	}
	want := []string{EventAssetDown, EventMonitorUp, EventBackupFailed}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v (canonical order, de-duplicated)", got, want)
	}
	errs = errorsOf(t, func(v *httpx.Validator) { normalizeEvents(v, []string{"asset.down", "test"}) })
	if errs["events"] == "" {
		t.Fatalf("pseudo-event accepted")
	}
	if got := normalizeEvents(httpx.NewValidator(), nil); got == nil || len(got) != 0 {
		t.Fatalf("empty list must normalise to [], got %#v", got)
	}
}

func TestNormalizeConfig(t *testing.T) {
	var cfg map[string]any
	errs := errorsOf(t, func(v *httpx.Validator) {
		cfg = normalizeConfig(v, TypeTelegram, map[string]any{"chat_id": float64(-100123)})
	})
	if len(errs) != 0 || cfg["chat_id"] != "-100123" {
		t.Fatalf("telegram config: %v %v", cfg, errs)
	}
	errs = errorsOf(t, func(v *httpx.Validator) { normalizeConfig(v, TypeTelegram, nil) })
	if errs["config.chat_id"] != "is required" {
		t.Fatalf("missing chat_id: %v", errs)
	}
	errs = errorsOf(t, func(v *httpx.Validator) { normalizeConfig(v, TypeDiscord, map[string]any{"username": "x"}) })
	if errs["config.username"] == "" {
		t.Fatalf("unknown config key accepted: %v", errs)
	}
	errs = errorsOf(t, func(v *httpx.Validator) { cfg = normalizeConfig(v, TypeWebhook, nil) })
	if len(errs) != 0 || cfg == nil || len(cfg) != 0 {
		t.Fatalf("webhook config: %#v %v", cfg, errs)
	}
}

func TestSecretValidationAndRequired(t *testing.T) {
	errs := errorsOf(t, func(v *httpx.Validator) {
		validateSecretUpdates(v, TypeWebhook, map[string]string{"webhook_url": "https://x.example", "url": "nope"})
		checkRequiredSecrets(v, TypeWebhook, mergeSecrets(nil, map[string]string{"url": "nope"}))
	})
	if errs["secrets.webhook_url"] == "" || errs["secrets.url"] == "" || len(errs) != 2 {
		t.Fatalf("errors %v", errs)
	}
	// "" clears and is accepted, but a required key must remain set.
	errs = errorsOf(t, func(v *httpx.Validator) {
		validateSecretUpdates(v, TypeDiscord, map[string]string{"webhook_url": ""})
		checkRequiredSecrets(v, TypeDiscord, mergeSecrets(map[string]string{"webhook_url": validDiscordURL}, map[string]string{"webhook_url": ""}))
	})
	if errs["secrets.webhook_url"] != "is required" {
		t.Fatalf("clearing a required secret: %v", errs)
	}
	// Optional secret can be cleared.
	errs = errorsOf(t, func(v *httpx.Validator) {
		upd := map[string]string{"signing_secret": ""}
		validateSecretUpdates(v, TypeWebhook, upd)
		checkRequiredSecrets(v, TypeWebhook, mergeSecrets(map[string]string{"url": "https://a.example", "signing_secret": "0123456789abcdef"}, upd))
	})
	if len(errs) != 0 {
		t.Fatalf("clearing optional secret: %v", errs)
	}
}

func TestIsBlockedIP(t *testing.T) {
	blocked := []string{"169.254.169.254", "169.254.0.1", "fe80::1", "fe80::1%eth0", "::ffff:169.254.169.254",
		"0.0.0.0", "0.1.2.3", "::", "224.0.0.1", "ff02::1", "255.255.255.255", "100.100.100.200", "fd00:ec2::254",
		"64:ff9b::a9fe:a9fe"}
	allowed := []string{"127.0.0.1", "::1", "10.0.0.5", "192.168.1.1", "172.16.0.1", "8.8.8.8", "2606:4700::1111", "100.64.0.1"}
	for _, s := range blocked {
		if !isBlockedIP(netip.MustParseAddr(s)) {
			t.Errorf("%s should be blocked", s)
		}
	}
	for _, s := range allowed {
		if isBlockedIP(netip.MustParseAddr(s)) {
			t.Errorf("%s should be allowed", s)
		}
	}
}
