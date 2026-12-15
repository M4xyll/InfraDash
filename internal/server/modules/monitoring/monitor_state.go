package monitoring

import "fmt"

// maxConsecutiveFailures caps the counter (it only matters up to the
// threshold, and the column is a 32-bit integer).
const maxConsecutiveFailures = 1_000_000

// monitorState is the mutable state of a monitor relevant to transitions.
type monitorState struct {
	Status    string
	Failures  int
	Threshold int
	Enabled   bool
}

// nextMonitorState applies one check result: a success resets the failure
// counter and marks the monitor up; a failure increments it and marks the
// monitor down once failure_threshold consecutive failures are reached
// (until then the previous status is kept). Disabled monitors stay paused
// (a manual check on them is recorded but does not count).
func nextMonitorState(cur monitorState, ok bool) monitorState {
	next := cur
	switch {
	case !cur.Enabled:
		next.Status = statusPaused
	case ok:
		next.Failures = 0
		next.Status = statusUp
	default:
		if next.Failures < maxConsecutiveFailures {
			next.Failures++
		}
		if next.Failures >= cur.Threshold {
			next.Status = statusDown
		}
	}
	return next
}

// transitionReason is the status_events reason of a monitor transition.
func transitionReason(to string, failures int, errMsg string) string {
	if to == statusDown {
		if failures == 1 {
			return truncate("check failed: "+errMsg, maxErrorLen)
		}
		return truncate(fmt.Sprintf("%d consecutive failures: %s", failures, errMsg), maxErrorLen)
	}
	if to == statusUp {
		return "check succeeded"
	}
	return ""
}

// maxErrorLen bounds stored error messages.
const maxErrorLen = 500

// truncate shortens s to at most n bytes without splitting a UTF-8 rune.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && s[cut]&0xC0 == 0x80 {
		cut--
	}
	return s[:cut]
}
