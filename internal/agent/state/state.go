// Package state persists the runtime state of "infradash-agent run"
// (/var/lib/infradash-agent/state.json): last report outcome, last inventory,
// and the last configuration pushed by the server. "status" reads it; only
// "run" writes it.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/infradash/infradash/internal/agent/fsutil"
	"github.com/infradash/infradash/pkg/protocol"
)

// maxFileSize bounds the state file read.
const maxFileSize = 256 << 10

// maxErrorLen bounds the stored error message.
const maxErrorLen = 512

// State is the content of state.json.
type State struct {
	// AgentID identifies the enrollment the state belongs to: after a
	// re-enrollment, an older state must not be reported as current.
	AgentID         string     `json:"agent_id"`
	ServerURL       string     `json:"server_url"`
	Version         string     `json:"version"` // agent version that wrote the state
	StartedAt       time.Time  `json:"started_at"`
	LastReportAt    *time.Time `json:"last_report_at"`
	LastSuccess     bool       `json:"last_success"`
	LastSuccessAt   *time.Time `json:"last_success_at"`
	LastError       string     `json:"last_error"`
	LastInventoryAt *time.Time `json:"last_inventory_at"`
	// ServerConfig is the last AgentConfig received, applied at startup so the
	// configured intervals hold from the first report.
	ServerConfig *protocol.AgentConfig `json:"server_config"`
	UpdatedAt    time.Time             `json:"updated_at"`
}

// Load reads a state file. A missing file returns (nil, nil): the agent has
// simply not reported yet.
func Load(path string) (*State, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read state: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxFileSize+1))
	if err != nil {
		return nil, fmt.Errorf("read state: %w", err)
	}
	if len(data) > maxFileSize {
		return nil, fmt.Errorf("read state: %s is too large", path)
	}
	var st State
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("read state %s: invalid JSON", path)
	}
	return &st, nil
}

// Save writes the state atomically with mode 0600.
func Save(path string, st *State) error {
	if st == nil {
		return errors.New("save state: nil state")
	}
	st.LastError = Truncate(st.LastError, maxErrorLen)
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("create state directory: %w", err)
	}
	if err := fsutil.WriteFileAtomic(path, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("write state: %w", err)
	}
	return nil
}

// Truncate cuts s to at most n bytes without splitting a UTF-8 sequence.
func Truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && s[cut]&0xC0 == 0x80 {
		cut--
	}
	return s[:cut] + "…"
}
