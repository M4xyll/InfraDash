package app

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strings"

	"github.com/infradash/infradash/internal/server/config"
	"github.com/infradash/infradash/internal/server/secrets"
)

// setupTokenLength is the length of generated setup tokens (~190 bits).
const setupTokenLength = 32

// announceSetup arms the one-time setup token when no user exists yet and
// prints it, with the setup URL, so that only someone with access to the
// server logs can claim a fresh instance.
func (a *App) announceSetup(ctx context.Context) error {
	needs, err := a.auth.NeedsSetup(ctx)
	if err != nil {
		return fmt.Errorf("check first-run state: %w", err)
	}
	if !needs {
		return nil
	}
	token, shown := a.cfg.SetupToken, "(the value of INFRADASH_SETUP_TOKEN)"
	if token == "" {
		if token, err = secrets.RandomString(setupTokenLength); err != nil {
			return fmt.Errorf("generate setup token: %w", err)
		}
		// The generated token must be printed: it is the only way for the
		// operator to learn it. A token chosen via the environment is not.
		shown = token
	}
	a.auth.SetSetupToken(token)
	for _, line := range setupBanner(setupURL(a.cfg), shown) {
		a.log.Warn(line)
	}
	return nil
}

func setupBanner(url, token string) []string {
	rule := strings.Repeat("=", 72)
	return []string{
		rule,
		"  InfraDash is not set up yet: create the first administrator account.",
		"",
		"    Open:         " + url,
		"    Setup token:  " + token,
		"",
		"  Keep this token secret. It is required once and is replaced on every",
		"  restart until setup is completed (set INFRADASH_SETUP_TOKEN to fix it).",
		rule,
	}
}

// setupURL returns the /setup URL: INFRADASH_PUBLIC_URL when configured,
// else derived from the listen address (wildcard addresses → localhost).
func setupURL(cfg *config.Config) string {
	if cfg.PublicURL != "" {
		return cfg.PublicURL + "/setup"
	}
	scheme := "http"
	if cfg.TLSEnabled() {
		scheme = "https"
	}
	host, port, err := net.SplitHostPort(cfg.Listen)
	if err != nil {
		return scheme + "://localhost/setup"
	}
	if ip, err := netip.ParseAddr(host); host == "" || (err == nil && ip.IsUnspecified()) {
		host = "localhost"
	}
	return scheme + "://" + net.JoinHostPort(host, port) + "/setup"
}
