package monitoring

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

// recordTimeout bounds each database step of a check (load, record).
const recordTimeout = 10 * time.Second

// specOf builds the checker input of a monitor.
func specOf(mon *Monitor) checkSpec {
	return checkSpec{
		Type: mon.Type, Target: mon.Target, Port: mon.Port,
		Timeout:    time.Duration(mon.TimeoutMS) * time.Millisecond,
		HTTPMethod: mon.HTTPMethod, ExpectedStatus: mon.ExpectedStatus,
		HTTPKeyword: mon.HTTPKeyword, VerifyTLS: mon.VerifyTLS,
	}
}

// scheduledCheck is the scheduler job: check one enabled monitor and record
// the result. Deleted or disabled monitors are skipped silently (the
// scheduler is told about them separately).
func (m *Module) scheduledCheck(ctx context.Context, id string) {
	lctx, cancel := context.WithTimeout(ctx, recordTimeout)
	mon, err := loadMonitor(lctx, m.pool, id)
	cancel()
	if err != nil {
		if _, ok := httpx.AsError(err); !ok && ctx.Err() == nil {
			m.log.Error("monitoring: load monitor for check failed", "monitor_id", id, "err", err)
		}
		return
	}
	if !mon.Enabled {
		return
	}
	if _, err := m.checkAndRecord(ctx, &mon); err != nil && ctx.Err() == nil {
		if _, ok := httpx.AsError(err); !ok {
			m.log.Error("monitoring: record check result failed", "monitor_id", id, "err", err)
		}
	}
}

// checkAndRecord probes the monitor then records the result and any status
// transition atomically; events are published after commit.
func (m *Module) checkAndRecord(ctx context.Context, mon *Monitor) (MonitorResult, error) {
	out := m.checkers.run(ctx, specOf(mon))
	ts := m.now().UTC().Truncate(time.Microsecond)
	if ctx.Err() != nil && !out.OK {
		// Shutting down or client gone: the failure is ours, not the target's.
		return MonitorResult{}, ctx.Err()
	}
	res := MonitorResult{TS: ts, OK: out.OK, LatencyMS: out.LatencyMS, Error: out.Error}

	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()
	var cur Monitor
	var prev, next monitorState
	err := db.WithTx(wctx, m.pool, func(tx pgx.Tx) error {
		var err error
		if cur, err = lockMonitor(wctx, tx, mon.ID); err != nil {
			return err
		}
		if err := insertResult(wctx, tx, mon.ID, ts, &out); err != nil {
			return err
		}
		prev = monitorState{Status: cur.Status, Failures: cur.ConsecutiveFailures, Threshold: cur.FailureThreshold, Enabled: cur.Enabled}
		next = nextMonitorState(prev, out.OK)
		changed := next.Status != prev.Status
		if err := updateMonitorAfterCheck(wctx, tx, mon.ID, next, changed, ts, &out); err != nil {
			return err
		}
		if changed {
			reason := transitionReason(next.Status, next.Failures, out.Error)
			return insertMonitorEvent(wctx, tx, mon.ID, prev.Status, next.Status, reason, ts)
		}
		return nil
	})
	if err != nil {
		return res, err
	}
	if next.Status != prev.Status {
		errMsg := ""
		if next.Status == statusDown {
			errMsg = out.Error
		}
		m.monitorStatusChanged(&cur, prev.Status, next.Status, errMsg)
	}
	return res, nil
}

// checkNow serves POST /monitors/{id}/check: runs the check immediately,
// at most once per manualCheckEvery per monitor.
func (m *Module) checkNow(ctx context.Context, id string) (MonitorResult, error) {
	mon, err := loadMonitor(ctx, m.pool, id)
	if err != nil {
		return MonitorResult{}, err
	}
	if ok, wait := m.checkRate.AllowOrRetry(id); !ok {
		return MonitorResult{}, newRetryError(wait)
	}
	// The check outlives a client disconnect only for its own timeout.
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Duration(mon.TimeoutMS)*time.Millisecond+5*time.Second)
	defer cancel()
	res, err := m.checkAndRecord(cctx, &mon)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return MonitorResult{}, httpx.Internal(err)
		}
		return MonitorResult{}, err
	}
	m.audit.Log(ctx, audit.Entry{
		Action: "monitor.check", TargetType: "monitor", TargetID: mon.ID,
		Metadata: map[string]any{"name": mon.Name, "ok": res.OK},
	})
	return res, nil
}

// retryError is a 429 carrying the delay before the next allowed attempt
// (sent as Retry-After by the handler).
type retryError struct {
	api     *httpx.Error
	seconds int
}

func newRetryError(wait time.Duration) *retryError {
	secs := max(1, int(math.Ceil(wait.Seconds())))
	e := httpx.NewError(http.StatusTooManyRequests, httpx.CodeRateLimited,
		"This monitor was checked less than "+strconv.Itoa(int(manualCheckEvery.Seconds()))+
			" seconds ago, retry in "+strconv.Itoa(secs)+" s")
	return &retryError{api: e, seconds: secs}
}

func (e *retryError) Error() string { return e.api.Error() }

func (e *retryError) Unwrap() error { return e.api }
