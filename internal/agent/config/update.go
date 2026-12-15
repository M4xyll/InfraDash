package config

import (
	"fmt"
	"strings"

	"github.com/infradash/infradash/internal/agent/fsutil"
)

// Update is a partial change of the collector settings, applied by
// "infradash-agent configure" when an installer re-runs without enrolling
// again (Docker access granted or revoked, Proxmox token created or
// rotated, node certificate re-pinned). Nil fields are left untouched.
type Update struct {
	Docker             *bool
	Proxmox            *ProxmoxMode
	ProxmoxURL         *string
	ProxmoxTokenID     *string
	ProxmoxTokenSecret *string // secret; set together with ProxmoxTokenID
	ProxmoxFingerprint *string
}

// Apply changes c and returns the names of the settings that actually
// changed (never their values: the list is printed and logged).
func (u Update) Apply(c *Config) []string {
	var changed []string
	set := func(name string, dst *string, v *string) {
		if v == nil {
			return
		}
		if nv := strings.TrimSpace(*v); nv != *dst {
			*dst = nv
			changed = append(changed, name)
		}
	}
	if u.Docker != nil && *u.Docker != c.Collectors.Docker {
		c.Collectors.Docker = *u.Docker
		changed = append(changed, "collectors.docker")
	}
	if u.Proxmox != nil && *u.Proxmox != c.Collectors.Proxmox {
		c.Collectors.Proxmox = *u.Proxmox
		changed = append(changed, "collectors.proxmox")
	}
	set("proxmox.url", &c.Proxmox.URL, u.ProxmoxURL)
	set("proxmox.token_id", &c.Proxmox.TokenID, u.ProxmoxTokenID)
	set("proxmox.token_secret", &c.Proxmox.TokenSecret, u.ProxmoxTokenSecret)
	set("proxmox.fingerprint_sha256", &c.Proxmox.FingerprintSHA256, u.ProxmoxFingerprint)
	return changed
}

// Empty reports whether the update changes nothing.
func (u Update) Empty() bool {
	return u.Docker == nil && u.Proxmox == nil && u.ProxmoxURL == nil && u.ProxmoxTokenID == nil &&
		u.ProxmoxTokenSecret == nil && u.ProxmoxFingerprint == nil
}

// SaveExisting validates c and atomically rewrites the existing file at path,
// keeping its mode and owner (root:infradash-agent 0640 once an installer
// secured it): unlike Save, it never leaves a file the service cannot read.
func SaveExisting(path string, c *Config) error {
	if err := c.Validate(); err != nil {
		return fmt.Errorf("refusing to save an invalid config: %w", err)
	}
	data, err := c.Marshal()
	if err != nil {
		return err
	}
	if err := fsutil.ReplaceFileAtomic(path, data); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}
