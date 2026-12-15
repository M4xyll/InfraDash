package steps

import (
	"os"
	"strings"
	"testing"

	"github.com/infradash/infradash/deploy"
)

// directives returns the non-comment, non-blank lines of a unit file.
func directives(unit string) []string {
	var out []string
	for _, l := range strings.Split(unit, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			out = append(out, l)
		}
	}
	return out
}

// The unit lives in three places (this template, install.sh and
// deploy/systemd); a hardening fix applied to one only is a regression.
func TestUnitCopiesAgree(t *testing.T) {
	want := strings.Join(directives(RenderUnit("")), "\n")
	if !strings.Contains(want, "ProtectHome=read-only") || strings.Contains(want, "ProtectHome=true") {
		t.Fatalf("ProtectHome must be read-only (RF-08):\n%s", want)
	}

	script := string(deploy.InstallScript)
	start := strings.Index(script, "render_unit() {")
	body, ok := "", start >= 0
	if ok {
		rest := script[start:]
		from := strings.Index(rest, "cat <<EOF\n")
		to := strings.Index(rest, "\nEOF\n")
		ok = from >= 0 && to > from
		if ok {
			body = rest[from+len("cat <<EOF\n") : to]
		}
	}
	if !ok {
		t.Fatal("render_unit heredoc not found in install.sh")
	}
	if got := strings.Join(directives(strings.ReplaceAll(body, "$groups", "")), "\n"); got != want {
		t.Errorf("install.sh unit differs from RenderUnit:\n%s\n---\n%s", got, want)
	}

	file, err := os.ReadFile("../../../deploy/systemd/infradash-agent.service")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(directives(string(file)), "\n"); got != want {
		t.Errorf("deploy/systemd unit differs from RenderUnit:\n%s\n---\n%s", got, want)
	}
}
