package runner

import (
	"log/slog"
	"time"

	"github.com/infradash/infradash/internal/agent/state"
	"github.com/infradash/infradash/pkg/protocol"
)

// stateRewriteEvery bounds how often an unchanged state is rewritten (the
// last_report_at refresh): writing every 10 s would wear SD cards and flash.
const stateRewriteEvery = 60 * time.Second

// statusRecorder maintains state.json. Outcome changes (success ↔ failure,
// new error, inventory delivered, new server config) are written at once so
// installers polling "status" see the first success immediately.
type statusRecorder struct {
	path string // "" disables persistence
	log  *slog.Logger

	st        state.State
	lastWrite time.Time
	writeErr  bool // last write failed (logged once until it works again)
}

func newStatusRecorder(path string, log *slog.Logger, base state.State) *statusRecorder {
	return &statusRecorder{path: path, log: log, st: base}
}

// report records the outcome of one report attempt.
func (s *statusRecorder) report(now time.Time, err error, inventorySent bool, cfg *protocol.AgentConfig) {
	at := now.UTC()
	msg := ""
	if err != nil {
		msg = state.Truncate(err.Error(), 512)
	}
	changed := s.st.LastReportAt == nil || s.st.LastSuccess != (err == nil) || s.st.LastError != msg || inventorySent
	s.st.LastReportAt = &at
	s.st.LastSuccess = err == nil
	s.st.LastError = msg
	if err == nil {
		s.st.LastSuccessAt = &at
	}
	if inventorySent {
		s.st.LastInventoryAt = &at
	}
	if cfg != nil && (s.st.ServerConfig == nil || *s.st.ServerConfig != *cfg) {
		c := *cfg
		s.st.ServerConfig = &c
		changed = true
	}
	if changed || now.Sub(s.lastWrite) >= stateRewriteEvery {
		s.write(now)
	}
}

// setIdentity updates the enrollment the state belongs to (re-enrollment
// picked up after a 401).
func (s *statusRecorder) setIdentity(agentID, serverURL string) {
	s.st.AgentID, s.st.ServerURL = agentID, serverURL
}

// flush writes the current state (shutdown).
func (s *statusRecorder) flush(now time.Time) { s.write(now) }

func (s *statusRecorder) write(now time.Time) {
	if s.path == "" {
		return
	}
	s.st.UpdatedAt = now.UTC()
	if err := state.Save(s.path, &s.st); err != nil {
		if !s.writeErr {
			s.log.Warn("cannot write the state file (\"infradash-agent status\" will be stale)", "path", s.path, "err", err)
		}
		s.writeErr = true
		return
	}
	s.writeErr = false
	s.lastWrite = now
}
