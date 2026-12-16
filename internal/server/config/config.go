// Package config loads and validates the server configuration from the
// environment. Every variable also accepts a "<NAME>_FILE" variant pointing to a
// file containing the value (Docker/Kubernetes secrets).
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Config is the immutable runtime configuration of the server.
type Config struct {
	DatabaseURL     string
	SecretKey       []byte // 32 bytes, AES-256-GCM key for secrets at rest
	Listen          string
	PublicURL       string // normalised, without trailing slash; may be empty
	TLSCert         string
	TLSKey          string
	TrustedProxies  []netip.Prefix
	InsecureCookies bool
	SetupToken      string // empty → generated at startup when setup is needed
	DistDir         string
	LogLevel        slog.Level
	LogFormat       string // json | text
	Dev             bool
	Version         string // injected by main (ldflags)
	// In-app updates (Settings → Version): URL and shared token of the
	// "updater" sidecar (deploy/updater). Empty URL = feature disabled.
	UpdaterURL   string
	UpdaterToken string
	UpdateImage  string // image updates are installed from
}

// TLSEnabled reports whether the server terminates TLS itself.
func (c *Config) TLSEnabled() bool { return c.TLSCert != "" && c.TLSKey != "" }

// SecureCookies reports whether cookies must carry the Secure attribute.
func (c *Config) SecureCookies() bool { return !c.InsecureCookies }

// Load reads the configuration from the process environment.
func Load(version string) (*Config, error) {
	return LoadFrom(os.Getenv, version)
}

// LoadFrom reads the configuration using the given lookup function (tests).
func LoadFrom(getenv func(string) string, version string) (*Config, error) {
	get := func(name string) (string, error) {
		if v := getenv(name); v != "" {
			return strings.TrimSpace(v), nil
		}
		if path := getenv(name + "_FILE"); path != "" {
			b, err := os.ReadFile(path)
			if err != nil {
				return "", fmt.Errorf("%s_FILE: %w", name, err)
			}
			return strings.TrimSpace(string(b)), nil
		}
		return "", nil
	}

	var errs []error
	must := func(v string, err error) string {
		if err != nil {
			errs = append(errs, err)
		}
		return v
	}

	c := &Config{Version: version}
	c.DatabaseURL = must(get("INFRADASH_DATABASE_URL"))
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("INFRADASH_DATABASE_URL is required"))
	}

	rawKey := must(get("INFRADASH_SECRET_KEY"))
	if rawKey == "" {
		errs = append(errs, errors.New("INFRADASH_SECRET_KEY is required (generate one with: openssl rand -base64 32)"))
	} else {
		key, err := base64.StdEncoding.DecodeString(rawKey)
		if err != nil {
			key, err = base64.RawURLEncoding.DecodeString(rawKey)
		}
		switch {
		case err != nil:
			errs = append(errs, errors.New("INFRADASH_SECRET_KEY must be base64 encoded"))
		case len(key) != 32:
			errs = append(errs, fmt.Errorf("INFRADASH_SECRET_KEY must decode to 32 bytes, got %d", len(key)))
		default:
			c.SecretKey = key
		}
	}

	c.Listen = orDefault(must(get("INFRADASH_LISTEN")), ":8080")

	if pu := must(get("INFRADASH_PUBLIC_URL")); pu != "" {
		u, err := url.Parse(pu)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			errs = append(errs, errors.New("INFRADASH_PUBLIC_URL must be an absolute http(s) URL"))
		} else {
			c.PublicURL = strings.TrimRight(u.Scheme+"://"+u.Host+u.Path, "/")
		}
	}

	c.TLSCert = must(get("INFRADASH_TLS_CERT"))
	c.TLSKey = must(get("INFRADASH_TLS_KEY"))
	if (c.TLSCert == "") != (c.TLSKey == "") {
		errs = append(errs, errors.New("INFRADASH_TLS_CERT and INFRADASH_TLS_KEY must be set together"))
	}

	if tp := must(get("INFRADASH_TRUSTED_PROXIES")); tp != "" {
		for _, part := range strings.Split(tp, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if !strings.Contains(part, "/") {
				if a, err := netip.ParseAddr(part); err == nil {
					part = netip.PrefixFrom(a, a.BitLen()).String()
				}
			}
			p, err := netip.ParsePrefix(part)
			if err != nil {
				errs = append(errs, fmt.Errorf("INFRADASH_TRUSTED_PROXIES: invalid CIDR %q", part))
				continue
			}
			c.TrustedProxies = append(c.TrustedProxies, p.Masked())
		}
	}

	var err error
	if c.InsecureCookies, err = parseBool(must(get("INFRADASH_INSECURE_COOKIES")), false); err != nil {
		errs = append(errs, fmt.Errorf("INFRADASH_INSECURE_COOKIES: %w", err))
	}
	if c.Dev, err = parseBool(must(get("INFRADASH_DEV")), false); err != nil {
		errs = append(errs, fmt.Errorf("INFRADASH_DEV: %w", err))
	}

	c.SetupToken = must(get("INFRADASH_SETUP_TOKEN"))
	if c.SetupToken != "" && len(c.SetupToken) < 16 {
		errs = append(errs, errors.New("INFRADASH_SETUP_TOKEN must be at least 16 characters"))
	}

	// In-app updates: both variables (or neither) must be set.
	c.UpdaterURL = strings.TrimRight(must(get("INFRADASH_UPDATER_URL")), "/")
	c.UpdaterToken = must(get("INFRADASH_UPDATER_TOKEN"))
	switch {
	case c.UpdaterURL != "" && c.UpdaterToken == "":
		errs = append(errs, errors.New("INFRADASH_UPDATER_URL is set but INFRADASH_UPDATER_TOKEN is empty"))
	case c.UpdaterURL != "":
		if u, err := url.Parse(c.UpdaterURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			errs = append(errs, errors.New("INFRADASH_UPDATER_URL must be an absolute http(s) URL"))
		}
	}
	c.UpdateImage = orDefault(must(get("INFRADASH_UPDATE_IMAGE")), "ghcr.io/m4xyll/infradash")

	c.DistDir = orDefault(must(get("INFRADASH_DIST_DIR")), "/opt/infradash/dist")

	switch strings.ToLower(orDefault(must(get("INFRADASH_LOG_LEVEL")), "info")) {
	case "debug":
		c.LogLevel = slog.LevelDebug
	case "info":
		c.LogLevel = slog.LevelInfo
	case "warn", "warning":
		c.LogLevel = slog.LevelWarn
	case "error":
		c.LogLevel = slog.LevelError
	default:
		errs = append(errs, errors.New("INFRADASH_LOG_LEVEL must be debug, info, warn or error"))
	}

	defFormat := "json"
	if c.Dev {
		defFormat = "text"
	}
	c.LogFormat = strings.ToLower(orDefault(must(get("INFRADASH_LOG_FORMAT")), defFormat))
	if c.LogFormat != "json" && c.LogFormat != "text" {
		errs = append(errs, errors.New("INFRADASH_LOG_FORMAT must be json or text"))
	}

	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return c, nil
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func parseBool(v string, def bool) (bool, error) {
	if v == "" {
		return def, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("invalid boolean %q", v)
	}
	return b, nil
}
