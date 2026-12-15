package steps

import (
	"fmt"
	"strings"
	"testing"
)

func TestNormalizeServerURL(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"https://dash.example.com/", "https://dash.example.com", true},
		{"  https://dash.example.com/infradash// ", "https://dash.example.com/infradash", true},
		{"http://10.0.0.5:8080", "http://10.0.0.5:8080", true},
		{"dash.example.com", "", false},
		{"ftp://dash.example.com", "", false},
		{"https://user:pw@dash.example.com", "", false},
		{"https://dash.example.com/?x=1", "", false},
		{"https://", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		got, err := NormalizeServerURL(c.in)
		if (err == nil) != c.ok || got != c.want {
			t.Errorf("NormalizeServerURL(%q) = %q, %v", c.in, got, err)
		}
	}
	if err := ValidateServerURL("http://x", false); err == nil {
		t.Error("plain http accepted without --insecure-http")
	}
	if err := ValidateServerURL("http://x", true); err != nil {
		t.Errorf("plain http refused with --insecure-http: %v", err)
	}
}

func TestValidateEnrollToken(t *testing.T) {
	valid := "ide_" + strings.Repeat("aZ9", 13) + "x"
	if err := ValidateEnrollToken(valid); err != nil {
		t.Errorf("valid token rejected: %v", err)
	}
	for _, bad := range []string{"", "ida_" + strings.Repeat("a", 40), "ide_short", "ide_" + strings.Repeat("a", 39) + "-"} {
		if ValidateEnrollToken(bad) == nil {
			t.Errorf("token %q accepted", bad)
		}
	}
}

func TestValidateName(t *testing.T) {
	if ValidateName("") != nil || ValidateName("web-01 (prod)") != nil {
		t.Error("valid names rejected")
	}
	if ValidateName("bad\x1bname") == nil || ValidateName(strings.Repeat("x", MaxNameLength+1)) == nil {
		t.Error("invalid names accepted")
	}
}

func TestNormalizeFingerprint(t *testing.T) {
	hex := strings.Repeat("ab", 32)
	colon := strings.ToUpper(strings.TrimSuffix(strings.Repeat("AB:", 32), ":"))
	for _, in := range []string{hex, colon, "sha256:" + hex} {
		got, err := NormalizeFingerprint(in)
		if err != nil || got != hex {
			t.Errorf("NormalizeFingerprint(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := NormalizeFingerprint("abcd"); err == nil {
		t.Error("short fingerprint accepted")
	}
	if _, err := NormalizeFingerprint(strings.Repeat("zz", 32)); err == nil {
		t.Error("non-hex fingerprint accepted")
	}
}

func TestParseChoices(t *testing.T) {
	for in, want := range map[string]Choice{"": ChoiceAsk, "YES": ChoiceYes, "false": ChoiceNo, "ask": ChoiceAsk} {
		if got, err := ParseDockerChoice(in); err != nil || got != want {
			t.Errorf("ParseDockerChoice(%q) = %v, %v", in, got, err)
		}
	}
	if _, err := ParseDockerChoice("maybe"); err == nil {
		t.Error("invalid docker choice accepted")
	}
	if got, _ := ParseProxmoxChoice(""); got != ChoiceAuto {
		t.Errorf("default proxmox choice = %v", got)
	}
	if _, err := ParseProxmoxChoice("ask"); err == nil {
		t.Error("proxmox accepted 'ask'")
	}
}

func TestSecretNeverPrinted(t *testing.T) {
	o := Options{Token: "ide_supersecretvalue"}
	for _, s := range []string{fmt.Sprintf("%v", o), fmt.Sprintf("%+v", o), fmt.Sprintf("%#v", o), fmt.Sprint(o.Token)} {
		if strings.Contains(s, "supersecret") {
			t.Errorf("secret printed: %s", s)
		}
	}
	if o.Token.Reveal() != "ide_supersecretvalue" {
		t.Error("Reveal lost the value")
	}
}

func TestOptionsMode(t *testing.T) {
	if (Options{}).Mode() != ModeInstall || (Options{Uninstall: true, PurgeProxmoxToken: true}).Mode() != ModeUninstall ||
		(Options{PurgeProxmoxToken: true}).Mode() != ModePurgeToken {
		t.Error("unexpected mode mapping")
	}
}
