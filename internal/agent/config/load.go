package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// maxFileSize bounds the config file read (a real one is well under 2 KiB).
const maxFileSize = 64 << 10

// Load reads and decodes the config file at path, applies defaults and
// returns non-fatal warnings (unsafe permissions). It does not validate: call
// Validate or ValidateEnrolled. A missing file yields an error matching
// fs.ErrNotExist.
func Load(path string) (*Config, []string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, fmt.Errorf("read config: %w", err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, nil, fmt.Errorf("read config: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("read config: %s is not a regular file", path)
	}
	warnings := PermissionWarnings(path, info.Mode())

	data, err := io.ReadAll(io.LimitReader(f, maxFileSize+1))
	if err != nil {
		return nil, warnings, fmt.Errorf("read config: %w", err)
	}
	if len(data) > maxFileSize {
		return nil, warnings, fmt.Errorf("read config: %s is larger than %d KiB", path, maxFileSize>>10)
	}
	cfg, err := Parse(data)
	if err != nil {
		return nil, warnings, fmt.Errorf("config %s: %w", path, err)
	}
	return cfg, warnings, nil
}

// Parse decodes YAML content over the defaults. Unknown keys are rejected so
// a typo (e.g. "insecure_htttp") cannot silently weaken or disable a setting.
func Parse(data []byte) (*Config, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, errors.New("the file is empty")
	}
	cfg := Default()
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(cfg); err != nil {
		return nil, fmt.Errorf("invalid YAML: %s", cleanYAMLError(err))
	}
	cfg.applyDefaults()
	cfg.ServerURL = strings.TrimSpace(cfg.ServerURL)
	cfg.AgentID = strings.TrimSpace(cfg.AgentID)
	cfg.AgentToken = strings.TrimSpace(cfg.AgentToken)
	cfg.Proxmox.TokenSecret = strings.TrimSpace(cfg.Proxmox.TokenSecret)
	return cfg, nil
}

// quotedValue matches the values yaml.v3 quotes in type errors
// ("cannot unmarshal !!str `value` into bool").
var quotedValue = regexp.MustCompile("`[^`]*`")

// cleanYAMLError keeps yaml.v3 messages on one line and masks the quoted
// values: a secret pasted under the wrong key must not end up in a log.
func cleanYAMLError(err error) string {
	msg := quotedValue.ReplaceAllString(err.Error(), "`…`")
	return strings.Join(strings.Fields(strings.ReplaceAll(msg, "yaml: ", "")), " ")
}
