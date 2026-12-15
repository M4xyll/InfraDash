package integrations

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/integrationsapi"
	"github.com/infradash/infradash/pkg/proxmox"
)

const testFingerprint = "AB:CD:EF:01:23:45:67:89:AB:CD:EF:01:23:45:67:89:AB:CD:EF:01:23:45:67:89:AB:CD:EF:01:23:45:67:89"

func proxmoxEntry(t *testing.T) *typeEntry {
	t.Helper()
	reg, err := newRegistry([]typeEntry{proxmoxTypeEntry(&proxmoxEnv{rates: newRateTrackers(), log: discardLog()})}, nil)
	if err != nil {
		t.Fatal(err)
	}
	e, _ := reg.get(proxmoxTypeName)
	return e
}

func TestProxmoxValidation(t *testing.T) {
	e := proxmoxEntry(t)
	base := func() map[string]any {
		return map[string]any{"base_url": "https://pve.example.com:8006", "token_id": "infradash@pve!dashboard"}
	}
	secret := map[string]string{"token_secret": "0b9c7a1e-8d7c-4b41-9a51-3f4b8f6f7a10"}

	v := httpx.NewValidator()
	cfg, _ := validateFields(v, e, fieldCheck{Config: base(), Secrets: secret})
	if !v.Valid() {
		t.Fatalf("valid config rejected: %v", v.Err())
	}
	if cfg["verify_tls"] != true {
		t.Fatalf("verify_tls default not applied: %v", cfg)
	}

	cases := map[string]struct {
		edit  func(c map[string]any, s map[string]string)
		field string
	}{
		"http to remote host":  {func(c map[string]any, _ map[string]string) { c["base_url"] = "http://pve.example.com:8006" }, "config.base_url"},
		"query in url":         {func(c map[string]any, _ map[string]string) { c["base_url"] = "https://pve.example.com/?a=b" }, "config.base_url"},
		"bad token id":         {func(c map[string]any, _ map[string]string) { c["token_id"] = "root@pam" }, "config.token_id"},
		"bad fingerprint":      {func(c map[string]any, _ map[string]string) { c["tls_fingerprint_sha256"] = "AB:CD" }, "config.tls_fingerprint_sha256"},
		"insecure without pin": {func(c map[string]any, _ map[string]string) { c["verify_tls"] = false }, "config.verify_tls"},
		"secret with space":    {func(_ map[string]any, s map[string]string) { s["token_secret"] = "abc def" }, "secrets.token_secret"},
		"secret too long":      {func(_ map[string]any, s map[string]string) { s["token_secret"] = strings.Repeat("a", 257) }, "secrets.token_secret"},
		"missing secret":       {func(_ map[string]any, s map[string]string) { delete(s, "token_secret") }, "secrets.token_secret"},
		"missing url":          {func(c map[string]any, _ map[string]string) { delete(c, "base_url") }, "config.base_url"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cfg, sec := base(), map[string]string{"token_secret": secret["token_secret"]}
			c.edit(cfg, sec)
			v := httpx.NewValidator()
			validateFields(v, e, fieldCheck{Config: cfg, Secrets: sec})
			if v.Valid() {
				t.Fatal("invalid configuration accepted")
			}
			if d := errDetails(t, v); d[c.field] == "" {
				t.Fatalf("expected an error on %s, got %v", c.field, d)
			}
		})
	}

	// A pinned fingerprint allows disabling verification; loopback http is allowed.
	for _, cfg := range []map[string]any{
		{"base_url": "https://10.0.0.5:8006", "token_id": "infradash@pve!dashboard", "verify_tls": false, "tls_fingerprint_sha256": testFingerprint},
		{"base_url": "http://127.0.0.1:8006", "token_id": "infradash@pve!dashboard"},
	} {
		v := httpx.NewValidator()
		validateFields(v, e, fieldCheck{Config: cfg, Secrets: secret})
		if !v.Valid() {
			t.Fatalf("%v rejected: %v", cfg, v.Err())
		}
	}
}

func TestProxmoxOptionsMapping(t *testing.T) {
	o := proxmoxOptions(map[string]any{
		"base_url": "https://pve:8006", "token_id": "a@pve!b", "verify_tls": false, "tls_fingerprint_sha256": " " + testFingerprint + " ",
	}, map[string]string{"token_secret": "s"})
	if o.BaseURL != "https://pve:8006" || o.TokenID != "a@pve!b" || o.TokenSecret != "s" || o.VerifyTLS ||
		o.FingerprintSHA256 != testFingerprint || o.InsecureSkipVerify {
		t.Fatalf("options %v", o)
	}
	if o := proxmoxOptions(map[string]any{}, nil); !o.VerifyTLS {
		t.Fatal("verify_tls must default to true")
	}
	_, err := newProxmoxRunner(&proxmoxEnv{}, &integrationsapi.Instance{Config: map[string]any{"base_url": "https://pve:8006", "token_id": "a@pve!b"}})
	var pe *publicError
	if !errors.As(err, &pe) || !strings.HasPrefix(pe.msg, "Invalid configuration") {
		t.Fatalf("missing secret: %v", err)
	}
}

// TestProxmoxRunnerTest runs Test against a fake API pinned by fingerprint.
func TestProxmoxRunnerTest(t *testing.T) {
	const secret = "0b9c7a1e-8d7c-4b41-9a51-3f4b8f6f7a10"
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "PVEAPIToken=infradash@pve!dashboard="+secret {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api2/json/version":
			_, _ = w.Write([]byte(`{"data":{"version":"8.3.2","release":"8.3","repoid":"abc"}}`))
		case "/api2/json/cluster/status":
			_, _ = w.Write([]byte(`{"data":[{"type":"cluster","id":"cluster","name":"lab","nodes":1,"quorate":1},` +
				`{"type":"node","id":"node/pve1","name":"pve1","local":1,"online":1}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	// The pin-mismatch case makes the client abort handshakes on purpose.
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.StartTLS()
	defer srv.Close()
	sum := sha256.Sum256(srv.Certificate().Raw)
	cfg := map[string]any{"base_url": srv.URL, "token_id": "infradash@pve!dashboard", "verify_tls": false,
		"tls_fingerprint_sha256": proxmox.FormatFingerprint(sum[:])}

	run := func(secretValue string) (bool, string) {
		r, err := newProxmoxRunner(&proxmoxEnv{}, &integrationsapi.Instance{Config: cfg, Secrets: map[string]string{"token_secret": secretValue}})
		if err != nil {
			t.Fatal(err)
		}
		res, err := r.Test(context.Background())
		if err != nil {
			return false, publicMessage(err, newRedactor(map[string]string{"token_secret": secretValue}))
		}
		if res.Details["cluster"] != "lab" || res.Details["version"] != "8.3.2" {
			t.Fatalf("details %v", res.Details)
		}
		return res.OK, res.Message
	}
	if ok, msg := run(secret); !ok || !strings.Contains(msg, `cluster "lab"`) || !strings.Contains(msg, "8.3.2") {
		t.Fatalf("test: %v %q", ok, msg)
	}
	wrong := "ffffffff-8d7c-4b41-9a51-3f4b8f6f7a10"
	ok, msg := run(wrong)
	if ok || !strings.Contains(msg, "401") || !strings.Contains(msg, "PVEAuditor") || strings.Contains(msg, wrong) {
		t.Fatalf("auth failure: %v %q", ok, msg)
	}

	// A wrong pin is refused before any credential is sent.
	cfg["tls_fingerprint_sha256"] = testFingerprint
	ok, msg = run(secret)
	if ok || !strings.Contains(msg, "fingerprint") {
		t.Fatalf("pin mismatch: %v %q", ok, msg)
	}
}
