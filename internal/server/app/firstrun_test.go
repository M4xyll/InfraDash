package app

import (
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/server/config"
)

func TestSetupURL(t *testing.T) {
	tests := []struct {
		cfg  config.Config
		want string
	}{
		{config.Config{Listen: ":8080"}, "http://localhost:8080/setup"},
		{config.Config{Listen: "0.0.0.0:9000"}, "http://localhost:9000/setup"},
		{config.Config{Listen: "[::]:8080"}, "http://localhost:8080/setup"},
		{config.Config{Listen: "10.0.0.5:8080"}, "http://10.0.0.5:8080/setup"},
		{config.Config{Listen: "[2001:db8::1]:8443", TLSCert: "c", TLSKey: "k"}, "https://[2001:db8::1]:8443/setup"},
		{config.Config{Listen: ":8080", PublicURL: "https://dash.example.com/infra"}, "https://dash.example.com/infra/setup"},
	}
	for _, tt := range tests {
		if got := setupURL(&tt.cfg); got != tt.want {
			t.Errorf("setupURL(%+v) = %q, want %q", tt.cfg, got, tt.want)
		}
	}
}

func TestSetupBannerContainsTokenAndURL(t *testing.T) {
	lines := setupBanner("http://localhost:8080/setup", "TOKEN123")
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "http://localhost:8080/setup") || !strings.Contains(joined, "TOKEN123") {
		t.Fatalf("banner misses url or token:\n%s", joined)
	}
	for _, l := range lines {
		if strings.Contains(l, "\n") {
			t.Fatal("each banner line must be a single log record")
		}
	}
}
