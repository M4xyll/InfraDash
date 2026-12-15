package notifications

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/server/events"
)

var update = flag.Bool("update", false, "rewrite golden files")

var (
	instWithURL = instanceInfo{Name: "Home Lab", URL: "https://infradash.example.com"}
	instNoURL   = instanceInfo{Name: "Home Lab"}
)

func channelOf(typ string) *runtimeChannel {
	ch := &runtimeChannel{ID: "c1", Name: "ops", Type: typ, Config: map[string]any{}, Secrets: map[string]string{}}
	switch typ {
	case TypeWebhook:
		ch.Secrets[keyURL] = "https://hooks.example.com/infradash"
		ch.Secrets[keySigningSecret] = "0123456789abcdef-signing"
	case TypeDiscord:
		ch.Secrets[keyWebhookURL] = validDiscordURL
	case TypeSlack:
		ch.Secrets[keyWebhookURL] = validSlackURL
	case TypeTelegram:
		ch.Secrets[keyBotToken] = validBotToken
		ch.Config[keyChatID] = "-1001234567890"
	}
	return ch
}

func assetDownMessage(t *testing.T, name string) *Message {
	t.Helper()
	msg, ok := translate(context.Background(), events.Event{Type: events.AssetStatusChanged, At: testAt,
		Data: events.AssetStatusChangedData{AssetID: "4f1c2b8e-0000-4000-8000-000000000001", Kind: "server", Name: name,
			From: "up", To: "down", Reason: "agent offline"}}, nil)
	if !ok {
		t.Fatal("translate failed")
	}
	return msg
}

// golden compares the indented JSON body with testdata/<name>.golden.
func golden(t *testing.T, name string, body []byte) {
	t.Helper()
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, body, "", "  "); err != nil {
		t.Fatalf("%s: body is not JSON: %v\n%s", name, err, body)
	}
	pretty.WriteByte('\n')
	path := filepath.Join("testdata", name+".golden")
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, pretty.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%s: %v (run go test -run %s -update)", name, err, t.Name())
	}
	if !bytes.Equal(pretty.Bytes(), want) {
		t.Errorf("%s mismatch\n--- got ---\n%s\n--- want ---\n%s", name, pretty.Bytes(), want)
	}
}

func TestFormatGolden(t *testing.T) {
	down := assetDownMessage(t, "web-01")
	evil := assetDownMessage(t, `<b>evil</b> & @everyone <!channel>`)
	test := testMessage("ops", instNoURL, testAt)
	var burst []*Message
	for _, n := range []string{"web-01", "web-02", "db-01"} {
		burst = append(burst, assetDownMessage(t, n))
	}
	summary := summarize(burst, map[string]int{EventMonitorDown: 2}, sevCritical, testAt)

	cases := []struct {
		name string
		typ  string
		msg  *Message
		inst instanceInfo
	}{
		{"webhook_asset_down", TypeWebhook, down, instWithURL},
		{"webhook_test_no_url", TypeWebhook, test, instNoURL},
		{"discord_asset_down", TypeDiscord, down, instWithURL},
		{"discord_injection", TypeDiscord, evil, instNoURL},
		{"slack_asset_down", TypeSlack, down, instWithURL},
		{"slack_injection", TypeSlack, evil, instNoURL},
		{"slack_summary", TypeSlack, summary, instWithURL},
		{"telegram_asset_down", TypeTelegram, down, instWithURL},
		{"telegram_injection", TypeTelegram, evil, instNoURL},
		{"telegram_test", TypeTelegram, test, instNoURL},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := buildRequest(channelOf(c.typ), c.msg, c.inst, defaultTelegramAPI)
			if err != nil {
				t.Fatal(err)
			}
			if out.Header.Get("Content-Type") != "application/json" {
				t.Fatalf("content type %q", out.Header.Get("Content-Type"))
			}
			golden(t, c.name, out.Body)
		})
	}
}

func TestWebhookSignatureAndHeaders(t *testing.T) {
	ch := channelOf(TypeWebhook)
	out, err := buildRequest(ch, assetDownMessage(t, "web-01"), instWithURL, defaultTelegramAPI)
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, []byte(ch.Secrets[keySigningSecret]))
	mac.Write(out.Body)
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if got := out.Header.Get("X-InfraDash-Signature"); got != want {
		t.Fatalf("signature %q, want %q", got, want)
	}
	if out.Header.Get("X-InfraDash-Event") != EventAssetDown {
		t.Fatalf("event header %q", out.Header.Get("X-InfraDash-Event"))
	}
	// Known vector: HMAC-SHA256("key", "The quick brown fox jumps over the lazy dog").
	if got := signBody("key", []byte("The quick brown fox jumps over the lazy dog")); got !=
		"sha256=f7bc83f430538424b13298e6aa6fb143ef4d59a14946175997479dbc2d1a3cd8" {
		t.Fatalf("HMAC vector %q", got)
	}
	delete(ch.Secrets, keySigningSecret)
	out, _ = buildRequest(ch, assetDownMessage(t, "web-01"), instWithURL, defaultTelegramAPI)
	if out.Header.Get("X-InfraDash-Signature") != "" {
		t.Fatal("no signature without signing secret")
	}
	var p map[string]json.RawMessage
	if err := json.Unmarshal(out.Body, &p); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"event", "data", "at", "instance"} {
		if _, ok := p[k]; !ok {
			t.Fatalf("webhook payload misses %q: %s", k, out.Body)
		}
	}
}

func TestBuildRequestTargets(t *testing.T) {
	out, err := buildRequest(channelOf(TypeTelegram), testMessage("ops", instNoURL, testAt), instNoURL, "https://tg.example")
	if err != nil {
		t.Fatal(err)
	}
	if out.URL != "https://tg.example/bot"+validBotToken+"/sendMessage" || out.Host != "tg.example" {
		t.Fatalf("telegram target %q host %q", out.URL, out.Host)
	}
	ch := channelOf(TypeDiscord)
	delete(ch.Secrets, keyWebhookURL)
	if _, err := buildRequest(ch, testMessage("ops", instNoURL, testAt), instNoURL, ""); err != errMissingSecret {
		t.Fatalf("missing secret: %v", err)
	}
}

func TestTelegramLongMessageFallsBackToHeadline(t *testing.T) {
	msg := assetDownMessage(t, "web-01")
	msg.Detail = strings.Repeat("<x> ", 2000)
	body, err := formatTelegram("1", msg, instNoURL)
	if err != nil {
		t.Fatal(err)
	}
	var p telegramPayload
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatal(err)
	}
	if len([]rune(p.Text)) > telegramTextMax*6 || !strings.HasPrefix(p.Text, "<b>") || !strings.HasSuffix(p.Text, "</b>") {
		t.Fatalf("fallback text %q", truncate(p.Text, 200))
	}
	if strings.Contains(p.Text, "<x>") {
		t.Fatal("dynamic text must stay escaped")
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("héllo wörld", 5); got != "héll…" {
		t.Fatalf("got %q", got)
	}
	if got := truncate("short", 10); got != "short" {
		t.Fatalf("got %q", got)
	}
}
