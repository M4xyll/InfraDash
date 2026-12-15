package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/infradash/infradash/pkg/protocol"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lib", "state.json")
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	st := &State{
		AgentID: "a", ServerURL: "https://dash", Version: "1.0.0", StartedAt: now,
		LastReportAt: &now, LastSuccess: true, LastSuccessAt: &now, LastInventoryAt: &now,
		ServerConfig: &protocol.AgentConfig{ReportIntervalSeconds: 30, InventoryIntervalSeconds: 600},
		LastError:    strings.Repeat("é", 400),
	}
	if err := Save(path, st); err != nil {
		t.Fatalf("Save: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, %v", info.Mode(), err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.AgentID != "a" || !got.LastSuccess || got.ServerConfig.ReportIntervalSeconds != 30 || !got.LastReportAt.Equal(now) {
		t.Fatalf("round trip = %+v", got)
	}
	if len(got.LastError) > maxErrorLen+len("…") || !strings.HasSuffix(got.LastError, "…") {
		t.Fatalf("error not truncated: %d bytes", len(got.LastError))
	}
}

func TestLoadMissingAndCorrupt(t *testing.T) {
	dir := t.TempDir()
	st, err := Load(filepath.Join(dir, "none.json"))
	if st != nil || err != nil {
		t.Fatalf("missing = %v, %v", st, err)
	}
	bad := filepath.Join(dir, "bad.json")
	_ = os.WriteFile(bad, []byte("{not json"), 0o600)
	if _, err := Load(bad); err == nil {
		t.Fatal("corrupt state accepted")
	}
}

func TestTruncate(t *testing.T) {
	if Truncate("abc", 5) != "abc" || Truncate("abcdef", 3) != "abc…" {
		t.Fatal("ascii truncation")
	}
	if got := Truncate("aé", 2); got != "a…" {
		t.Fatalf("utf-8 truncation = %q", got)
	}
}

func TestBuildStatus(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.FixedZone("CET", 3600))
	e := Enrollment{Enrolled: true, AgentID: "a", AssetID: "asset", ServerURL: "https://dash"}
	st := &State{AgentID: "a", Version: "1.2.3", LastReportAt: &now, LastSuccess: true}

	s := BuildStatus(e, st, "9.9.9")
	if !s.LastSuccess || s.Version != "1.2.3" || s.LastReportAt.Location() != time.UTC || s.LastInventoryAt != nil {
		t.Fatalf("status = %+v", s)
	}

	// A state from a previous enrollment is ignored.
	s = BuildStatus(Enrollment{Enrolled: true, AgentID: "b"}, st, "9.9.9")
	if s.LastSuccess || s.LastReportAt != nil || s.Version != "9.9.9" {
		t.Fatalf("stale state used: %+v", s)
	}

	// JSON keeps nullable fields as null and every documented key.
	data, _ := json.Marshal(BuildStatus(Enrollment{}, nil, "dev"))
	for _, key := range []string{`"enrolled":false`, `"agent_id":""`, `"asset_id":""`, `"server_url":""`,
		`"last_report_at":null`, `"last_success":false`, `"last_error":""`, `"last_inventory_at":null`, `"version":"dev"`} {
		if !strings.Contains(string(data), key) {
			t.Errorf("status JSON %s lacks %s", data, key)
		}
	}
}
