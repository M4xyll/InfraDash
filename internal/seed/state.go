package seed

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

// State is what the seeder must remember between runs: the agent secrets
// (shown once by the server), the webhook signing secret and the time the
// history was drawn against. It holds secrets: the file is written 0600.
type State struct {
	Server        string               `json:"server"`
	Seed          uint64               `json:"seed"`
	Size          Size                 `json:"size"`
	SeededAt      time.Time            `json:"seeded_at"`
	Agents        map[string]AgentCred `json:"agents"`
	WebhookID     string               `json:"webhook_integration_id"`
	WebhookSecret string               `json:"webhook_signing_secret"`
	UsersPassword string               `json:"users_password"`
	KioskURL      string               `json:"kiosk_url"`
}

// AgentCred is an enrolled fake agent.
type AgentCred struct {
	AssetID string `json:"asset_id"`
	AgentID string `json:"agent_id"`
	Token   string `json:"token"`
}

// LoadState reads a state file; a missing file is an empty state.
func LoadState(path string) (*State, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &State{Agents: map[string]AgentCred{}}, nil
	}
	if err != nil {
		return nil, err
	}
	var st State
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("state file %s: %w", path, err)
	}
	if st.Agents == nil {
		st.Agents = map[string]AgentCred{}
	}
	return &st, nil
}

// Save writes the state atomically with mode 0600.
func (st *State) Save(path string) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".infradash-seed-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

const base62 = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

// RandomSecret returns n random base62 characters (crypto/rand: these are
// real credentials of the demo instance, not part of the deterministic plan).
func RandomSecret(n int) string {
	b := make([]byte, n)
	max := big.NewInt(int64(len(base62)))
	for i := range b {
		v, err := rand.Int(rand.Reader, max)
		if err != nil {
			panic(err) // crypto/rand never fails on supported platforms
		}
		b[i] = base62[v.Int64()]
	}
	return string(b)
}
