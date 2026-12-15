package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func ptr[T any](v T) *T { return &v }

func TestUpdateApply(t *testing.T) {
	c := validConfig()
	c.Collectors.Docker = false
	if got := (Update{}).Apply(c); len(got) != 0 {
		t.Fatalf("empty update changed %v", got)
	}
	u := Update{
		Docker:             ptr(true),
		Proxmox:            ptr(ProxmoxOn),
		ProxmoxURL:         ptr(DefaultProxmoxURL), // unchanged
		ProxmoxTokenID:     ptr(" infradash@pve!agent "),
		ProxmoxTokenSecret: ptr(testPVESecret),
		ProxmoxFingerprint: ptr(testProxmoxPin),
	}
	got := u.Apply(c)
	want := []string{"collectors.docker", "collectors.proxmox", "proxmox.token_id", "proxmox.token_secret", "proxmox.fingerprint_sha256"}
	if !slices.Equal(got, want) {
		t.Fatalf("changed = %v, want %v", got, want)
	}
	if !c.Collectors.Docker || c.Collectors.Proxmox != ProxmoxOn || c.Proxmox.TokenID != "infradash@pve!agent" ||
		c.Proxmox.TokenSecret != testPVESecret || c.Proxmox.FingerprintSHA256 != testProxmoxPin {
		t.Fatalf("update not applied: %s", c)
	}
	if err := c.Validate(); err != nil {
		t.Fatalf("updated config invalid: %v", err)
	}
	// Applying the same update again is a no-op (installers re-run it).
	if again := u.Apply(c); len(again) != 0 {
		t.Fatalf("second apply changed %v", again)
	}
	for _, name := range got {
		if strings.Contains(name, testPVESecret) {
			t.Fatal("change list leaked the secret")
		}
	}
}

func TestUpdateEmpty(t *testing.T) {
	if !(Update{}).Empty() || (Update{Docker: ptr(false)}).Empty() {
		t.Fatal("Empty is wrong")
	}
}

func TestSaveExistingKeepsModeAndRejectsInvalid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent.yaml")
	c := validConfig()
	if err := Save(path, c); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}
	c.Collectors.Docker = false
	if err := SaveExisting(path, c); err != nil {
		t.Fatalf("SaveExisting: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("mode = %v, %v (want 0640 kept)", info.Mode(), err)
	}
	back, _, err := Load(path)
	if err != nil || back.Collectors.Docker {
		t.Fatalf("reloaded %v, %v", back, err)
	}

	// Proxmox forced on without a token is refused and the file is kept.
	c.Collectors.Proxmox = ProxmoxOn
	if err := SaveExisting(path, c); err == nil {
		t.Fatal("expected an invalid config to be refused")
	}
	if back, _, _ := Load(path); back.Collectors.Proxmox != ProxmoxAuto {
		t.Fatalf("file modified by a refused save: %s", back)
	}
}
