package steps

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestParseChecksums(t *testing.T) {
	data := []byte("# comment\n" + strings.Repeat("0a", 32) + "  linux-amd64-infradash-agent\n" +
		strings.Repeat("1b", 32) + " *linux-arm64-infradash-agent\n\n")
	sums, err := ParseChecksums(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(sums) != 2 {
		t.Fatalf("got %d entries", len(sums))
	}
	if _, ok := sums["linux-arm64-infradash-agent"]; !ok {
		t.Error("binary-mode marker not stripped")
	}
	for _, bad := range []string{"", "nothex  name\n", strings.Repeat("0a", 31) + "  name\n", "abc\n"} {
		if _, err := ParseChecksums([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	a, b := sums["linux-amd64-infradash-agent"], sums["linux-arm64-infradash-agent"]
	if DigestEqual(a, b) || !DigestEqual(a, a) {
		t.Error("DigestEqual wrong")
	}
}

func TestCertFingerprintPEM(t *testing.T) {
	data := selfSignedPEM(t)
	got, err := CertFingerprintPEM(append([]byte("junk\n"), data...))
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(data)
	cert, _ := x509.ParseCertificate(block.Bytes)
	if want := FormatFingerprint(sha256.Sum256(cert.Raw)); got != want {
		t.Errorf("fingerprint = %s, want %s", got, want)
	}
	if len(got) != 95 || strings.ToUpper(got) != got {
		t.Errorf("unexpected format %q", got)
	}
	if _, err := CertFingerprintPEM([]byte("no pem here")); err == nil {
		t.Error("garbage accepted")
	}
}

func TestRedactor(t *testing.T) {
	r := NewRedactor("s3cr3t-value-123")
	in := `token ide_AbCdEfGhIjKlMnOpQrStUvWxYz0123456789ABCD and ida_zzzzzzzzzzzz, value s3cr3t-value-123, {"value":"5f0b9d0c-aaaa"} agent_token: abcdefgh`
	out := r.Redact(in)
	for _, leak := range []string{"AbCdEf", "zzzzzzzz", "s3cr3t", "5f0b9d0c", "abcdefgh"} {
		if strings.Contains(out, leak) {
			t.Errorf("leak %q in %q", leak, out)
		}
	}
	if !strings.Contains(out, "ide_"+redactedMarker) {
		t.Errorf("prefix not kept: %q", out)
	}
	wrapped := WithHint(errors.New("bad ide_AbCdEfGhIjKlMnOpQrStUvWxYz0123456789ABCD"), "hint!")
	re := r.RedactError(wrapped)
	if strings.Contains(re.Error(), "AbCdEf") || HintOf(re) != "hint!" {
		t.Errorf("RedactError = %q / %q", re, HintOf(re))
	}
}

func TestClockSkew(t *testing.T) {
	sent := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	recv := sent.Add(400 * time.Millisecond)
	skew, ok := ClockSkew(sent.Add(5*time.Minute).Format(http.TimeFormat), sent, recv)
	if !ok || skew != 4*time.Minute+59*time.Second {
		t.Errorf("skew = %v, %v", skew, ok)
	}
	if _, ok := ClockSkew("", sent, recv); ok {
		t.Error("empty header parsed")
	}
	info := ServerInfo{HasDate: true, ClockSkew: -3 * time.Minute}
	if !info.SkewTooLarge() {
		t.Error("3 min skew not flagged")
	}
	info.ClockSkew = 90 * time.Second
	if info.SkewTooLarge() {
		t.Error("90 s skew flagged")
	}
}

func TestRenderUnit(t *testing.T) {
	plain := RenderUnit("")
	if !strings.Contains(plain, "\nSupplementaryGroups=\n") || strings.Contains(plain, "{{") {
		t.Errorf("unit without docker:\n%s", plain)
	}
	for _, must := range []string{"NoNewPrivileges=true", "ProtectSystem=strict", "CapabilityBoundingSet=\n",
		"ExecStart=/usr/local/bin/infradash-agent run --config /etc/infradash-agent/agent.yaml", "UMask=0077"} {
		if !strings.Contains(plain, must) {
			t.Errorf("unit lacks %q", must)
		}
	}
	if !strings.Contains(RenderUnit("docker"), "\nSupplementaryGroups=docker\n") {
		t.Error("docker group not rendered")
	}
}

func TestParseOSRelease(t *testing.T) {
	if got := ParseOSRelease([]byte("NAME=\"Ubuntu\"\nPRETTY_NAME=\"Ubuntu 24.04 LTS\"\n")); got != "Ubuntu 24.04 LTS" {
		t.Errorf("got %q", got)
	}
	if got := ParseOSRelease([]byte("NAME=Alpine\nVERSION_ID=3.20\n")); got != "Alpine 3.20" {
		t.Errorf("got %q", got)
	}
}

func TestProxmoxParsing(t *testing.T) {
	secret, err := ParseTokenSecret([]byte("warning: x\n" + `{"full-tokenid":"infradash@pve!agent","info":{"privsep":"0"},"value":"abc-123"}`))
	if err != nil || secret != "abc-123" {
		t.Errorf("ParseTokenSecret = %q, %v", secret, err)
	}
	if _, err := ParseTokenSecret([]byte(`{"value":""}`)); err == nil {
		t.Error("empty secret accepted")
	}
	if !TokenListed([]byte(`[{"tokenid":"agent"},{"tokenid":"other"}]`), "agent") || TokenListed([]byte(`[]`), "agent") {
		t.Error("TokenListed wrong")
	}
	if !alreadyExists(errors.New("create user failed: user 'infradash@pve' already exists")) {
		t.Error("alreadyExists wrong")
	}
	if !notFound(errors.New("no such token 'agent' for user")) {
		t.Error("notFound wrong")
	}
}

func TestParseColonDB(t *testing.T) {
	groups := parseColonDB([]byte("docker:x:998:alice,infradash-agent\nbad line\nwheel:x:10:\n"), true)
	if len(groups) != 2 || !groups[0].HasMember("infradash-agent") || groups[1].HasMember("x") {
		t.Errorf("groups = %+v", groups)
	}
	users := parseColonDB([]byte("infradash-agent:x:990:991:InfraDash:/nonexistent:/usr/sbin/nologin\n"), false)
	if len(users) != 1 || users[0].ID != 990 || users[0].GID != 991 {
		t.Errorf("users = %+v", users)
	}
}

func TestParseAgentStatus(t *testing.T) {
	st, err := ParseAgentStatus([]byte(`log line
{"enrolled":true,"agent_id":"a","asset_id":"b","server_url":"https://x","last_report_at":"2026-12-15T10:00:00Z","last_success":true,"last_error":"","last_inventory_at":null,"version":"1.0.0"}`))
	if err != nil || !st.Enrolled || st.LastReportAt == nil || st.LastInventoryAt != nil {
		t.Fatalf("status = %+v, %v", st, err)
	}
	start := time.Date(2026, 12, 15, 10, 0, 0, 500, time.UTC)
	if !reportedSince(st, start) {
		t.Error("report in the same second rejected")
	}
	if reportedSince(st, start.Add(2*time.Second)) {
		t.Error("stale report accepted")
	}
}

func TestParseAgentConfig(t *testing.T) {
	enrolled, server, id, fp, insecure := parseAgentConfig([]byte("server_url: https://x\nagent_id: a1\nagent_token: ida_x\ntls:\n  fingerprint_sha256: ab\n  insecure_http: true\n"))
	if !enrolled || server != "https://x" || id != "a1" || fp != "ab" || !insecure {
		t.Errorf("got %v %q %q %q %v", enrolled, server, id, fp, insecure)
	}
	if enrolled, _, _, _, _ := parseAgentConfig([]byte("server_url: https://x\nagent_token: \"\"\n")); enrolled {
		t.Error("empty token considered enrolled")
	}
}

func TestTrackerOverall(t *testing.T) {
	tr := NewTracker(3)
	tr.Apply(PlanReady{Steps: []StepInfo{{ID: "a", Weight: 1}, {ID: "b", Weight: 3}}})
	tr.Apply(StepDone{ID: "a"})
	tr.Apply(StepStarted{Step: StepInfo{ID: "b"}})
	tr.Apply(StepProgress{ID: "b", Fraction: 0.5})
	if got := tr.Overall(); got != 0.625 {
		t.Errorf("overall = %v", got)
	}
	for i := 0; i < 5; i++ {
		tr.Apply(StepLog{ID: "b", Line: "x"})
	}
	if len(tr.Logs) != 3 {
		t.Errorf("logs not capped: %d", len(tr.Logs))
	}
	tr.Apply(StepFailed{ID: "b", Err: errors.New("boom"), Hint: "h"})
	if f, ok := tr.Failed(); !ok || f.Hint != "h" {
		t.Error("failure not tracked")
	}
}

type stepClock struct{ now time.Time }

func (c *stepClock) Now() time.Time                       { c.now = c.now.Add(200 * time.Millisecond); return c.now }
func (c *stepClock) After(time.Duration) <-chan time.Time { return nil }

func TestProgressReader(t *testing.T) {
	var last Transfer
	n := 0
	pr := newProgressReader(strings.NewReader(strings.Repeat("x", 1000)), 1000, &stepClock{}, func(tr Transfer) { last = tr; n++ })
	buf := make([]byte, 100)
	for {
		if _, err := pr.Read(buf); err == io.EOF {
			break
		}
	}
	if last.Done != 1000 || last.Fraction() != 1 || n == 0 || last.BytesPerSec <= 0 {
		t.Errorf("last = %+v (reports %d)", last, n)
	}
	if (Transfer{Total: -1}).Fraction() != -1 {
		t.Error("unknown size should be indeterminate")
	}
}
