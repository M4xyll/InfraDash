package cli

import (
	"errors"
	"testing"

	"github.com/infradash/infradash/internal/installer/steps"
)

func env(kv map[string]string) func(string) string {
	return func(k string) string { return kv[k] }
}

func TestParseDefaults(t *testing.T) {
	f, err := Parse(nil, env(nil))
	if err != nil {
		t.Fatal(err)
	}
	o := f.Options
	if o.Docker != steps.ChoiceAsk || o.Proxmox != steps.ChoiceAuto || o.Mode() != steps.ModeInstall {
		t.Errorf("defaults: %+v", o)
	}
	if f.Plain || f.NoAnimations || f.Demo || f.Help || f.Version || !o.Token.IsZero() {
		t.Errorf("unexpected flags: %+v", f)
	}
}

func TestParseAllFlags(t *testing.T) {
	tok := "ide_" + "A1b2C3d4E5f6G7h8I9j0K1l2M3n4O5p6Q7r8S9t0"
	f, err := Parse([]string{
		"--token", tok, "--server", "https://dash.example.com", "--name", "web-01",
		"--docker", "yes", "--proxmox=no", "--insecure-http", "--tls-fingerprint", "AB:CD",
		"--reenroll", "--yes", "--plain", "--no-animations",
	}, env(map[string]string{steps.EnvEnrollToken: "ide_fromenv"}))
	if err != nil {
		t.Fatal(err)
	}
	o := f.Options
	if o.Token.Reveal() != tok {
		t.Error("--token must win over the environment")
	}
	if o.ServerURL != "https://dash.example.com" || o.Name != "web-01" || o.Docker != steps.ChoiceYes ||
		o.Proxmox != steps.ChoiceNo || !o.InsecureHTTP || o.TLSFingerprint != "AB:CD" || !o.Reenroll || !o.Yes {
		t.Errorf("options: %+v", o)
	}
	if !f.Plain || !f.NoAnimations {
		t.Errorf("ui flags: %+v", f)
	}
}

func TestParseTokenFromEnvironment(t *testing.T) {
	f, err := Parse(nil, env(map[string]string{steps.EnvEnrollToken: "  ide_secret  "}))
	if err != nil {
		t.Fatal(err)
	}
	if f.Options.Token.Reveal() != "ide_secret" {
		t.Errorf("token = %q", f.Options.Token.Reveal())
	}
}

func TestParseModes(t *testing.T) {
	f, err := Parse([]string{"--uninstall", "--purge-proxmox-token"}, env(nil))
	if err != nil || f.Options.Mode() != steps.ModeUninstall || !f.Options.PurgeProxmoxToken {
		t.Errorf("uninstall: %+v, %v", f.Options, err)
	}
	f, err = Parse([]string{"--purge-proxmox-token"}, env(nil))
	if err != nil || f.Options.Mode() != steps.ModePurgeToken {
		t.Errorf("purge: %+v, %v", f.Options, err)
	}
}

func TestParseHiddenDemo(t *testing.T) {
	f, err := Parse([]string{"--demo"}, env(map[string]string{"INFRADASH_DEMO_FAIL": "verify"}))
	if err != nil || !f.Demo || f.DemoFail != "verify" {
		t.Errorf("demo: %+v, %v", f, err)
	}
	f, _ = Parse(nil, env(map[string]string{"INFRADASH_DEMO_FAIL": "verify"}))
	if f.DemoFail != "" {
		t.Error("failure injection must only apply to --demo")
	}
}

func TestParseHelpAndVersion(t *testing.T) {
	for _, a := range []string{"-h", "--help"} {
		if f, err := Parse([]string{a}, env(nil)); err != nil || !f.Help {
			t.Errorf("%s: %+v %v", a, f, err)
		}
	}
	if f, err := Parse([]string{"--version"}, env(nil)); err != nil || !f.Version {
		t.Errorf("--version: %+v %v", f, err)
	}
}

func TestParseErrors(t *testing.T) {
	cases := [][]string{
		{"--docker", "maybe"},
		{"--proxmox", "sometimes"},
		{"--unknown"},
		{"stray"},
		{"--token"},
	}
	for _, args := range cases {
		if _, err := Parse(args, env(nil)); !errors.Is(err, ErrUsage) {
			t.Errorf("%v: err = %v, want ErrUsage", args, err)
		}
	}
}

func TestUsePlain(t *testing.T) {
	tty := terminal{stdoutTTY: true, stdinTTY: true}
	cases := []struct {
		name string
		f    Flags
		t    terminal
		want bool
	}{
		{"tty", Flags{}, tty, false},
		{"--plain", Flags{Plain: true}, tty, true},
		{"--yes", Flags{Options: steps.Options{Yes: true}}, tty, true},
		{"piped stdout", Flags{}, terminal{stdinTTY: true}, true},
		{"TERM=dumb", Flags{}, terminal{stdoutTTY: true, stdinTTY: true, dumb: true}, true},
		{"NO_COLOR", Flags{}, terminal{stdoutTTY: true, stdinTTY: true, noColor: true}, true},
		{"no input", Flags{}, terminal{stdoutTTY: true}, true},
	}
	for _, c := range cases {
		if got := usePlain(c.f, c.t); got != c.want {
			t.Errorf("%s: usePlain = %v, want %v", c.name, got, c.want)
		}
	}
}
