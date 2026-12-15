package state

import "time"

// Status is the output of "infradash-agent status --json" (agent-protocol.md
// §7). Installers poll it to confirm the first successful report. Nullable
// fields are null, never omitted (asset_name is an optional addition).
type Status struct {
	Enrolled        bool       `json:"enrolled"`
	AgentID         string     `json:"agent_id"`
	AssetID         string     `json:"asset_id"`
	AssetName       string     `json:"asset_name,omitempty"`
	ServerURL       string     `json:"server_url"`
	LastReportAt    *time.Time `json:"last_report_at"`
	LastSuccess     bool       `json:"last_success"`
	LastError       string     `json:"last_error"`
	LastInventoryAt *time.Time `json:"last_inventory_at"`
	Version         string     `json:"version"`
}

// Enrollment is the subset of the config the status needs.
type Enrollment struct {
	Enrolled  bool
	AgentID   string
	AssetID   string
	AssetName string
	ServerURL string
}

// BuildStatus merges the enrollment facts and the persisted state. A state
// written for another agent id (before a re-enrollment) is ignored so a stale
// success is never reported for the new enrollment. binaryVersion is used
// when no state exists yet.
func BuildStatus(e Enrollment, st *State, binaryVersion string) Status {
	out := Status{
		Enrolled:  e.Enrolled,
		AgentID:   e.AgentID,
		AssetID:   e.AssetID,
		AssetName: e.AssetName,
		ServerURL: e.ServerURL,
		Version:   binaryVersion,
	}
	if st == nil || !e.Enrolled || st.AgentID != e.AgentID {
		return out
	}
	out.LastReportAt = utc(st.LastReportAt)
	out.LastSuccess = st.LastSuccess
	out.LastError = st.LastError
	out.LastInventoryAt = utc(st.LastInventoryAt)
	if st.Version != "" {
		out.Version = st.Version
	}
	return out
}

func utc(t *time.Time) *time.Time {
	if t == nil || t.IsZero() {
		return nil
	}
	u := t.UTC()
	return &u
}
