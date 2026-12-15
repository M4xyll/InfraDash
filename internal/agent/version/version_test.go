package version

import (
	"strings"
	"testing"

	"github.com/infradash/infradash/pkg/protocol"
)

func TestSanitize(t *testing.T) {
	cases := map[string]string{
		"":                       Dev,
		"  1.2.3  ":              "1.2.3",
		"v1.4.0-rc.1+g1a2b3c":    "v1.4.0-rc.1+g1a2b3c",
		"1.0 beta":               Dev,
		"1.0\r\nX-Injected: yes": Dev,
		"1.0é":                   Dev,
		strings.Repeat("9", 200): Dev,
	}
	for in, want := range cases {
		if got := Sanitize(in); got != want {
			t.Errorf("Sanitize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestInfo(t *testing.T) {
	i := New("1.2.3")
	if i.ProtocolVersion != protocol.Version || i.Go == "" || i.OS == "" || i.Arch == "" {
		t.Fatalf("incomplete info %+v", i)
	}
	if i.UserAgent() != "infradash-agent/1.2.3" {
		t.Errorf("UserAgent = %q", i.UserAgent())
	}
	if s := i.String(); !strings.HasPrefix(s, "infradash-agent 1.2.3 (protocol ") {
		t.Errorf("String = %q", s)
	}
	if New("bad version").UserAgent() != "infradash-agent/"+Dev {
		t.Error("an invalid version reached the User-Agent")
	}
}
