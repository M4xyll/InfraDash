package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/infradash/infradash/internal/agent/fsutil"
)

// fileHeader is written at the top of every saved config.
const fileHeader = `# InfraDash agent configuration (written by "infradash-agent enroll").
# Contains secrets: keep it owned by root, mode 0600 or 0640 (group infradash-agent).
# Reference: docs/agent-protocol.md §7.
`

// Marshal renders the configuration as YAML (secrets included: only for
// writing the file).
func (c *Config) Marshal() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString(fileHeader)
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(c); err != nil {
		return nil, fmt.Errorf("encode config: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("encode config: %w", err)
	}
	return buf.Bytes(), nil
}

// Save validates c and writes it atomically to path with mode 0600: a
// temporary file in the same directory is written, fsynced, then renamed over
// the target, and the directory is fsynced. Readers never observe a partial
// file, and a crash leaves either the old or the new config.
func Save(path string, c *Config) error {
	if err := c.Validate(); err != nil {
		return fmt.Errorf("refusing to save an invalid config: %w", err)
	}
	data, err := c.Marshal()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	if err := fsutil.WriteFileAtomic(path, data, 0o600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}

// CheckWritable verifies that a file can be created in the directory of path,
// without touching path itself. Enroll calls it before consuming a
// single-use token, so a read-only /etc cannot lose the returned secret.
func CheckWritable(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	f, err := os.CreateTemp(dir, ".agent-write-check-*")
	if err != nil {
		return fmt.Errorf("config directory %s is not writable: %w", dir, err)
	}
	name := f.Name()
	_ = f.Close()
	if err := os.Remove(name); err != nil {
		return fmt.Errorf("config directory %s: %w", dir, err)
	}
	return nil
}
