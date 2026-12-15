package steps

import "time"

// Event is emitted by the engine while it runs. Both UIs consume the same
// stream: [PlanReady] first, then per-step events, then [RunFinished] last.
type Event interface{ isEvent() }

// PlanReady lists the steps the engine is about to run.
type PlanReady struct {
	Mode  Mode
	Steps []StepInfo
}

// StepStarted marks the beginning of a step.
type StepStarted struct {
	Step StepInfo
	At   time.Time
}

// Transfer describes an ongoing download.
type Transfer struct {
	Done        int64         // bytes received
	Total       int64         // expected size, -1 when unknown
	BytesPerSec float64       // smoothed throughput
	ETA         time.Duration // 0 when unknown
}

// StepProgress reports partial completion of the running step.
type StepProgress struct {
	ID StepID
	// Fraction in [0,1], or -1 when the step cannot estimate its progress.
	Fraction float64
	Message  string
	Transfer *Transfer // set by downloads
}

// StepLog carries one (redacted) line of detail output.
type StepLog struct {
	ID   StepID
	Line string
}

// StepWarning is a non-fatal notice the user should read (clock skew,
// Docker root-equivalence, ...).
type StepWarning struct {
	ID      StepID
	Message string
}

// StepDone marks a successful (or skipped) step.
type StepDone struct {
	ID      StepID
	Skipped bool
	Message string
	Elapsed time.Duration
}

// StepFailed marks the step that stopped the run.
type StepFailed struct {
	ID      StepID
	Err     error // already redacted
	Hint    string
	Elapsed time.Duration
}

// RunFinished is always the last event of a run.
type RunFinished struct {
	Result *Result // nil when the run failed
	Err    error   // nil on success
}

func (PlanReady) isEvent()    {}
func (StepStarted) isEvent()  {}
func (StepProgress) isEvent() {}
func (StepLog) isEvent()      {}
func (StepWarning) isEvent()  {}
func (StepDone) isEvent()     {}
func (StepFailed) isEvent()   {}
func (RunFinished) isEvent()  {}

// Sink receives engine events. Implementations must be safe to call from
// the engine goroutine; they should not block for long.
type Sink interface {
	Emit(Event)
}

// SinkFunc adapts a function to [Sink].
type SinkFunc func(Event)

// Emit implements Sink.
func (f SinkFunc) Emit(e Event) { f(e) }

// MultiSink fans events out to several sinks, skipping nil ones.
func MultiSink(sinks ...Sink) Sink {
	return SinkFunc(func(e Event) {
		for _, s := range sinks {
			if s != nil {
				s.Emit(e)
			}
		}
	})
}

// ChanSink forwards events to a channel (blocking when it is full, which
// naturally throttles the engine to the UI's pace).
type ChanSink chan<- Event

// Emit implements Sink.
func (c ChanSink) Emit(e Event) { c <- e }
