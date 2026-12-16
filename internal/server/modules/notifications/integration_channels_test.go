package notifications_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/M4xyll/InfraDash/internal/server/auth/authtest"
	"github.com/M4xyll/InfraDash/internal/server/modules/notifications"
)

const (
	discordURL = "https://discord.com/api/webhooks/123456789012345678/abcdefghijklmnopqrstuvwxyz_ABCDEF-012345"
	botToken   = "123456789:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaw0"
)

func TestChannelCRUD(t *testing.T) {
	h := newHarness(t)
	a := h.admin

	res := a.Do(http.MethodPost, channelsPath, map[string]any{
		"name": " Ops webhook ", "type": "webhook",
		"events":  []string{"backup.failed", "asset.down", "asset.down"},
		"secrets": map[string]string{"url": "https://hooks.example.com/x/SECRETPATH", "signing_secret": signingSecret},
	}).Expect(t, http.StatusCreated)
	if bytes.Contains(res.Body, []byte("SECRETPATH")) || bytes.Contains(res.Body, []byte(signingSecret)) {
		t.Fatalf("secrets leaked in response: %s", res.Body)
	}
	var raw json.RawMessage
	res.JSON(t, &raw)
	assertExactKeys(t, "NotificationChannel", raw, "id", "name", "type", "config", "secret_fields_set",
		"events", "enabled", "last_sent_at", "last_error", "created_at", "updated_at")
	if !strings.Contains(string(raw), `"last_sent_at":null`) || !strings.Contains(string(raw), `"config":{}`) {
		t.Fatalf("nullable/empty fields: %s", raw)
	}
	var ch notifications.Channel
	res.JSON(t, &ch)
	if ch.Name != "Ops webhook" || !ch.Enabled || ch.Type != "webhook" ||
		strings.Join(ch.Events, ",") != "asset.down,backup.failed" ||
		strings.Join(ch.SecretFieldsSet, ",") != "signing_secret,url" {
		t.Fatalf("created %+v", ch)
	}
	var enc []byte
	h.scalar(&enc, `SELECT secret_enc FROM notification_channels WHERE id = $1`, ch.ID)
	if len(enc) == 0 || bytes.Contains(enc, []byte("SECRETPATH")) {
		t.Fatal("secrets must be stored encrypted")
	}

	// List and get.
	var list struct {
		Items []notifications.Channel `json:"items"`
	}
	a.Do(http.MethodGet, channelsPath, nil).Expect(t, 200).JSON(t, &list)
	if len(list.Items) != 1 || list.Items[0].ID != ch.ID {
		t.Fatalf("list %+v", list.Items)
	}
	a.Do(http.MethodGet, channelsPath+"/"+ch.ID, nil).Expect(t, 200)
	a.Do(http.MethodGet, channelsPath+"/not-a-uuid", nil).Expect(t, 404)
	a.Do(http.MethodGet, channelsPath+"/00000000-0000-4000-8000-000000000000", nil).Expect(t, 404)

	// PATCH secrets: "" clears an optional key, missing keys are kept.
	a.Do(http.MethodPatch, channelsPath+"/"+ch.ID, map[string]any{
		"secrets": map[string]string{"signing_secret": ""}, "enabled": false,
	}).Expect(t, 200).JSON(t, &ch)
	if strings.Join(ch.SecretFieldsSet, ",") != "url" || ch.Enabled {
		t.Fatalf("after clearing signing_secret: %+v", ch)
	}
	if r := a.Do(http.MethodPatch, channelsPath+"/"+ch.ID, map[string]any{"secrets": map[string]string{"url": ""}}); r.Status != 422 {
		t.Fatalf("clearing the required url: %d %s", r.Status, r.Body)
	}
	a.Do(http.MethodPatch, channelsPath+"/"+ch.ID, map[string]any{"name": "Renamed", "events": []string{}}).
		Expect(t, 200).JSON(t, &ch)
	if ch.Name != "Renamed" || len(ch.Events) != 0 || strings.Join(ch.SecretFieldsSet, ",") != "url" {
		t.Fatalf("after rename %+v", ch)
	}

	// Type change starts from empty config and secrets.
	if r := a.Do(http.MethodPatch, channelsPath+"/"+ch.ID, map[string]any{"type": "telegram"}); r.Status != 422 ||
		!strings.Contains(string(r.Body), "config.chat_id") || !strings.Contains(string(r.Body), "secrets.bot_token") {
		t.Fatalf("type change without settings: %d %s", r.Status, r.Body)
	}
	a.Do(http.MethodPatch, channelsPath+"/"+ch.ID, map[string]any{
		"type": "telegram", "config": map[string]any{"chat_id": -1001234567890},
		"secrets": map[string]string{"bot_token": botToken},
	}).Expect(t, 200).JSON(t, &ch)
	if ch.Type != "telegram" || ch.Config["chat_id"] != "-1001234567890" || strings.Join(ch.SecretFieldsSet, ",") != "bot_token" {
		t.Fatalf("after type change %+v", ch)
	}

	// Case-insensitive unique names.
	if r := a.Do(http.MethodPost, channelsPath, map[string]any{"name": "RENAMED", "type": "discord",
		"events": []string{"asset.down"}, "secrets": map[string]string{"webhook_url": discordURL}}); r.Status != 409 {
		t.Fatalf("duplicate name: %d %s", r.Status, r.Body)
	}
	other := h.createWebhook("Other", "https://hooks.example.com/y", []string{"asset.up"})
	if r := a.Do(http.MethodPatch, channelsPath+"/"+other.ID, map[string]any{"name": "renamed"}); r.Status != 409 {
		t.Fatalf("rename onto existing name: %d", r.Status)
	}

	a.Do(http.MethodDelete, channelsPath+"/"+ch.ID, nil).Expect(t, 204)
	a.Do(http.MethodDelete, channelsPath+"/"+ch.ID, nil).Expect(t, 404)
	a.Do(http.MethodGet, channelsPath+"/"+ch.ID, nil).Expect(t, 404)

	for action, n := range map[string]int{
		"notification.channel.create": 2, "notification.channel.update": 3, "notification.channel.delete": 1,
	} {
		if got := authtest.CountAudit(t, h.pool, action, true); got != n {
			t.Errorf("audit %s = %d, want %d", action, got, n)
		}
	}
	var meta string
	h.scalar(&meta, `SELECT metadata::text FROM audit_logs WHERE action = 'notification.channel.update' ORDER BY id LIMIT 1`)
	if strings.Contains(meta, signingSecret) || !strings.Contains(meta, "signing_secret") {
		t.Fatalf("audit metadata must name changed secret keys, never values: %s", meta)
	}
}

func TestChannelValidation(t *testing.T) {
	h := newHarness(t)
	cases := []struct {
		name  string
		body  map[string]any
		field string
	}{
		{"missing name", map[string]any{"type": "webhook", "events": []string{}, "secrets": map[string]string{"url": "https://a.example"}}, "name"},
		{"bad type", map[string]any{"name": "x", "type": "pagerduty", "events": []string{}}, "type"},
		{"missing events", map[string]any{"name": "x", "type": "webhook", "secrets": map[string]string{"url": "https://a.example"}}, "events"},
		{"unknown event", map[string]any{"name": "x", "type": "webhook", "events": []string{"asset.exploded"}, "secrets": map[string]string{"url": "https://a.example"}}, "events"},
		{"missing url", map[string]any{"name": "x", "type": "webhook", "events": []string{}}, "secrets.url"},
		{"metadata url", map[string]any{"name": "x", "type": "webhook", "events": []string{}, "secrets": map[string]string{"url": "http://169.254.169.254/"}}, "secrets.url"},
		{"short signing secret", map[string]any{"name": "x", "type": "webhook", "events": []string{}, "secrets": map[string]string{"url": "https://a.example", "signing_secret": "abc"}}, "secrets.signing_secret"},
		{"unknown secret", map[string]any{"name": "x", "type": "webhook", "events": []string{}, "secrets": map[string]string{"url": "https://a.example", "token": "x"}}, "secrets.token"},
		{"foreign discord host", map[string]any{"name": "x", "type": "discord", "events": []string{}, "secrets": map[string]string{"webhook_url": "https://evil.example/api/webhooks/123456789/abcdefghijklmnopqrstuvwxyz"}}, "secrets.webhook_url"},
		{"slack http", map[string]any{"name": "x", "type": "slack", "events": []string{}, "secrets": map[string]string{"webhook_url": "http://hooks.slack.com/services/T0001ABCDEFGH/B0002EFGHIJKL/MNOPQRSTUVWXYZABCDEFGHIJKL"}}, "secrets.webhook_url"},
		{"telegram chat", map[string]any{"name": "x", "type": "telegram", "events": []string{}, "config": map[string]any{"chat_id": "nope"}, "secrets": map[string]string{"bot_token": botToken}}, "config.chat_id"},
		{"telegram token", map[string]any{"name": "x", "type": "telegram", "events": []string{}, "config": map[string]any{"chat_id": "@ops_alerts"}, "secrets": map[string]string{"bot_token": "nope"}}, "secrets.bot_token"},
		{"email missing host", map[string]any{"name": "x", "type": "email", "events": []string{}, "config": map[string]any{"from": "infradash@example.com", "to": "ops@example.com"}}, "config.host"},
		{"email bad from", map[string]any{"name": "x", "type": "email", "events": []string{}, "config": map[string]any{"host": "smtp.example.com", "from": "not an address", "to": "ops@example.com"}}, "config.from"},
		{"email metadata host", map[string]any{"name": "x", "type": "email", "events": []string{}, "config": map[string]any{"host": "169.254.169.254", "from": "infradash@example.com", "to": "ops@example.com"}}, "config.host"},
		{"email bad port", map[string]any{"name": "x", "type": "email", "events": []string{}, "config": map[string]any{"host": "smtp.example.com", "port": "99999", "from": "infradash@example.com", "to": "ops@example.com"}}, "config.port"},
		{"config on webhook", map[string]any{"name": "x", "type": "webhook", "events": []string{}, "config": map[string]any{"x": 1}, "secrets": map[string]string{"url": "https://a.example"}}, "config.x"},
	}
	for _, c := range cases {
		res := h.admin.Do(http.MethodPost, channelsPath, c.body)
		var e struct {
			Error struct {
				Code    string            `json:"code"`
				Details map[string]string `json:"details"`
			} `json:"error"`
		}
		res.JSON(t, &e)
		if res.Status != 422 || e.Error.Code != "validation_failed" || e.Error.Details[c.field] == "" {
			t.Errorf("%s: %d %s", c.name, res.Status, res.Body)
		}
	}
	if r := h.admin.Do(http.MethodPost, channelsPath, `{"name":"x","type":"webhook","events":[],"bogus":1}`); r.Status != 422 {
		t.Errorf("unknown JSON field: %d", r.Status)
	}
	// Valid channels of every type.
	for _, body := range []map[string]any{
		{"name": "d", "type": "discord", "events": []string{"asset.down"}, "secrets": map[string]string{"webhook_url": discordURL}},
		{"name": "s", "type": "slack", "events": []string{"asset.down"}, "secrets": map[string]string{"webhook_url": "https://hooks.slack.com/services/T0001ABCDEFGH/B0002EFGHIJKL/MNOPQRSTUVWXYZABCDEFGHIJKL"}},
		{"name": "t", "type": "telegram", "events": []string{"asset.down"}, "enabled": false, "config": map[string]any{"chat_id": "@ops_alerts"}, "secrets": map[string]string{"bot_token": botToken}},
		{"name": "e", "type": "email", "events": []string{"asset.down"}, "config": map[string]any{"host": "smtp.example.com", "port": 465, "from": "infradash@example.com", "to": "ops@example.com, oncall@example.com", "username": "infradash"}, "secrets": map[string]string{"password": "hunter2"}},
	} {
		h.admin.Do(http.MethodPost, channelsPath, body).Expect(t, 201)
	}
}

func TestChannelPermissions(t *testing.T) {
	h := newHarness(t)
	ch := h.createWebhook("Ops", "https://hooks.example.com/x", []string{"asset.down"})
	viewer := h.login("viewer1", "viewer")
	viewer.Do(http.MethodGet, channelsPath, nil).Expect(t, 200)
	viewer.Do(http.MethodGet, channelsPath+"/"+ch.ID, nil).Expect(t, 200)
	body := map[string]any{"name": "v", "type": "webhook", "events": []string{}, "secrets": map[string]string{"url": "https://a.example"}}
	viewer.Do(http.MethodPost, channelsPath, body).Expect(t, 403)
	viewer.Do(http.MethodPatch, channelsPath+"/"+ch.ID, map[string]any{"name": "x"}).Expect(t, 403)
	viewer.Do(http.MethodDelete, channelsPath+"/"+ch.ID, nil).Expect(t, 403)
	viewer.Do(http.MethodPost, channelsPath+"/"+ch.ID+"/test", nil).Expect(t, 403)

	operator := h.login("operator1", "operator")
	operator.Do(http.MethodPatch, channelsPath+"/"+ch.ID, map[string]any{"name": "Ops 2"}).Expect(t, 200)

	// API tokens are limited to their scopes; no CSRF needed for bearer auth.
	tok := authtest.InsertAPIToken(t, h.pool, h.me.User.ID, "api", []string{"monitoring:read"})
	api := authtest.NewClient(t, h.h)
	api.Bearer = tok
	api.Do(http.MethodGet, channelsPath, nil).Expect(t, 200)
	api.Do(http.MethodPost, channelsPath, body).Expect(t, 403)

	// Cookie sessions need the CSRF token on writes.
	noCSRF := *h.admin
	noCSRF.CSRF = ""
	if r := noCSRF.Do(http.MethodDelete, channelsPath+"/"+ch.ID, nil); r.Status != 403 {
		t.Fatalf("missing CSRF: %d", r.Status)
	}
	anon := authtest.NewClient(t, h.h)
	anon.Do(http.MethodGet, channelsPath, nil).Expect(t, 401)
}
