package telemetry

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
)

func TestCleanText(t *testing.T) {
	cases := []struct {
		in   string
		max  int
		want string
	}{
		{"  web-01 ", 64, "web-01"},
		{"evil\x1b[31mname\n", 64, "evil[31mname"},
		{"tab\there\x7f", 64, "tabhere"},
		{"ünïcödé", 64, "ünïcödé"},
		{strings.Repeat("é", 10), 5, strings.Repeat("é", 5)}, // rune-safe truncation
		{"ab   cd", 3, "ab"},                                 // trimmed after truncation
	}
	for _, c := range cases {
		if got := cleanText(c.in, c.max); got != c.want {
			t.Errorf("cleanText(%q, %d) = %q, want %q", c.in, c.max, got, c.want)
		}
	}
}

func TestNormalizeMACs(t *testing.T) {
	got := normalizeMACs([]string{"AA:BB:CC:DD:EE:FF", "aa-bb-cc-dd-ee-ff", "00:00:00:00:00:00", "ff:ff:ff:ff:ff:ff",
		"not-a-mac", "02:42:ac:11:00:02 ", "aa:bb:cc:dd:ee"})
	want := []string{"aa:bb:cc:dd:ee:ff", "02:42:ac:11:00:02"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestCleanCapabilities(t *testing.T) {
	if cleanCapabilities(nil) != nil {
		t.Fatal("nil must stay nil (keeps the stored list)")
	}
	got := cleanCapabilities([]string{"zfs", "Docker", "docker", "bad cap", "", "proxmox", "x;rm -rf"})
	want := []string{"docker", "proxmox", "zfs"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := cleanCapabilities([]string{}); got == nil || len(got) != 0 {
		t.Fatalf("empty list must stay an empty list, got %#v", got)
	}
}

func TestClamps(t *testing.T) {
	if clampU64(math.MaxUint64) != math.MaxInt64 || clampU64(42) != 42 {
		t.Fatal("clampU64")
	}
	if clampFloat(math.NaN(), 0, 100) != 0 || clampFloat(150, 0, 100) != 100 || clampFloat(-1, 0, 100) != 0 ||
		clampFloat(55.5, 0, 100) != 55.5 {
		t.Fatal("clampFloat")
	}
}

func TestEnrollInputFrom(t *testing.T) {
	token := "ide_" + strings.Repeat("Ab3", 13) + "x"
	base := protocol.EnrollRequest{Token: token, ProtocolVersion: protocol.Version,
		Host:         protocol.HostInfo{Hostname: "web-01", Platform: "debian", PlatformVersion: "12.5"},
		MACAddresses: []string{"AA:BB:CC:DD:EE:01"}}

	in, err := enrollInputFrom(&base)
	if err != nil {
		t.Fatal(err)
	}
	if in.Name != "web-01" || in.Platform != "debian 12.5" || len(in.MACs) != 1 || in.MACs[0] != "aa:bb:cc:dd:ee:01" ||
		in.Capabilities == nil {
		t.Fatalf("input %+v", in)
	}

	req := base
	req.ProtocolVersion = protocol.Version + 1
	if _, err := enrollInputFrom(&req); errStatus(t, err) != 426 {
		t.Fatal("future protocol accepted")
	}
	req = base
	req.Token = "ida_" + token[4:]
	if _, err := enrollInputFrom(&req); err != errInvalidEnrollToken {
		t.Fatalf("agent token accepted as enrollment token: %v", err)
	}
	req = base
	req.Host.Hostname, req.Name = "", " \x00 "
	if _, err := enrollInputFrom(&req); errStatus(t, err) != 422 {
		t.Fatal("nameless host accepted")
	}
}

func TestTokenState(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	future, past := now.Add(time.Hour), now.Add(-time.Hour)
	cases := []struct {
		revoked   *time.Time
		uses, max int
		expires   time.Time
		want      string
	}{
		{nil, 0, 1, future, tokenActive},
		{nil, 1, 1, future, tokenExhausted},
		{nil, 1, 1, past, tokenExhausted},
		{nil, 0, 1, past, tokenExpired},
		{nil, 0, 1, now, tokenExpired},
		{&past, 0, 1, future, tokenRevoked},
		{&past, 5, 1, past, tokenRevoked},
	}
	for i, c := range cases {
		if got := tokenState(c.revoked, c.uses, c.max, c.expires, now); got != c.want {
			t.Errorf("case %d: got %s, want %s", i, got, c.want)
		}
	}
}

// The token travels in the script stream, never in the argv of sudo or bash
// (RF-10): nothing after the pipe may contain it.
func TestInstallCommands(t *testing.T) {
	c := installCommands("https://dash.example.com", "ide_SECRET")
	if c.Command != "(echo INFRADASH_ENROLL_TOKEN=ide_SECRET; curl -fsSL https://dash.example.com/install.sh) | sudo bash -s" {
		t.Fatalf("command %q", c.Command)
	}
	if c.PremiumCommand != c.Command+" -- --premium" {
		t.Fatalf("premium %q", c.PremiumCommand)
	}
	if c.UninstallCommand != "curl -fsSL https://dash.example.com/install.sh | sudo bash -s -- --uninstall" {
		t.Fatalf("uninstall %q", c.UninstallCommand)
	}
	for _, cmd := range []string{c.Command, c.PremiumCommand} {
		_, argv, _ := strings.Cut(cmd, ") | ")
		if strings.Contains(argv, "ide_") || strings.Contains(cmd, "--token") {
			t.Fatalf("token on a command line: %q", cmd)
		}
	}
}
