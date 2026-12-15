package steps

import (
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

// LogSink writes a timestamped, human-readable transcript of every event to
// the installer log (/var/log/infradash-installer.log, mode 0600). Event
// payloads are already redacted by the engine.
type LogSink struct {
	mu    sync.Mutex
	w     io.WriteCloser
	clock Clock
	err   error
}

// OpenLogSink opens (creating or appending) the log file with mode 0600.
func OpenLogSink(sys *System, path string) (*LogSink, error) {
	w, err := sys.FS.OpenAppend(path, 0o600)
	if err != nil {
		return nil, err
	}
	s := &LogSink{w: w, clock: sys.Clock}
	s.printf("==== infradash-installer started")
	return s, nil
}

// NewLogSink wraps an arbitrary writer (tests).
func NewLogSink(w io.WriteCloser, clock Clock) *LogSink { return &LogSink{w: w, clock: clock} }

// Emit implements Sink.
func (s *LogSink) Emit(e Event) {
	switch ev := e.(type) {
	case PlanReady:
		ids := make([]string, 0, len(ev.Steps))
		for _, st := range ev.Steps {
			ids = append(ids, string(st.ID))
		}
		s.printf("plan (%s): %s", ev.Mode, strings.Join(ids, ", "))
	case StepStarted:
		s.printf("[%s] started: %s", ev.Step.ID, ev.Step.Title)
	case StepProgress:
		if ev.Transfer == nil && ev.Message != "" {
			s.printf("[%s] %s", ev.ID, ev.Message)
		}
	case StepLog:
		s.printf("[%s] %s", ev.ID, ev.Line)
	case StepWarning:
		s.printf("[%s] WARNING: %s", ev.ID, ev.Message)
	case StepDone:
		state := "done"
		if ev.Skipped {
			state = "skipped"
		}
		s.printf("[%s] %s %s (%s)", ev.ID, state, ev.Message, ev.Elapsed.Round(time.Millisecond))
	case StepFailed:
		s.printf("[%s] FAILED: %v", ev.ID, ev.Err)
		if ev.Hint != "" {
			s.printf("[%s] hint: %s", ev.ID, ev.Hint)
		}
	case RunFinished:
		if ev.Err != nil {
			s.printf("==== finished with error: %v", ev.Err)
		} else {
			s.printf("==== finished successfully")
		}
	}
}

// Printf writes a free-form line (already free of secrets).
func (s *LogSink) Printf(format string, args ...any) { s.printf(format, args...) }

func (s *LogSink) printf(format string, args ...any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.w == nil || s.err != nil {
		return
	}
	line := fmt.Sprintf(format, args...)
	ts := time.Now()
	if s.clock != nil {
		ts = s.clock.Now()
	}
	_, s.err = fmt.Fprintf(s.w, "%s %s\n", ts.UTC().Format(time.RFC3339), strings.TrimRight(line, "\n"))
}

// Close closes the underlying file.
func (s *LogSink) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.w == nil {
		return nil
	}
	err := s.w.Close()
	s.w = nil
	return err
}
