package integrations

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"time"

	"github.com/M4xyll/InfraDash/internal/server/apitypes"
	"github.com/M4xyll/InfraDash/internal/server/httpx"
	"github.com/M4xyll/InfraDash/internal/server/integrationsapi"
)

// Run timeouts.
const (
	testTimeout    = 30 * time.Second
	maxSyncTimeout = 5 * time.Minute
	recordTimeout  = 5 * time.Second
)

// msgSecretsUnreadable is shown when the stored secrets cannot be decrypted.
const msgSecretsUnreadable = "The stored credentials cannot be decrypted (was the server secret key changed?): enter the secret fields again"

// syncTimeout bounds a sync by its interval, so that runs never pile up, and
// by maxSyncTimeout.
func syncTimeout(intervalSeconds int) time.Duration {
	d := time.Duration(intervalSeconds) * time.Second
	if d <= 0 || d > maxSyncTimeout {
		return maxSyncTimeout
	}
	return d
}

// runTarget is an integration loaded for a test or sync.
type runTarget struct {
	row        integrationRow
	entry      *typeEntry
	inst       *integrationsapi.Instance
	secretsErr error
}

func errTypeUnavailable() error {
	return httpx.Conflict("This integration type is not available on this server")
}

// loadTarget loads an integration with its decrypted secrets.
func (m *Module) loadTarget(ctx context.Context, id string) (*runTarget, error) {
	row, err := getIntegration(ctx, m.pool, id, false)
	if err != nil {
		return nil, err
	}
	if m.reg.hidden(row.Type) {
		return nil, errIntegrationNotFound()
	}
	e, ok := m.reg.get(row.Type)
	if !ok {
		return nil, errTypeUnavailable()
	}
	sec, secErr := openSecrets(m.box, row.ID, row.SecretEnc)
	return &runTarget{row: row, entry: e, secretsErr: secErr, inst: &integrationsapi.Instance{
		ID: row.ID, Type: row.Type, Name: row.Name, Enabled: row.Enabled, Config: row.Config, Secrets: sec,
		SyncInterval: time.Duration(row.SyncIntervalSeconds) * time.Second,
	}}, nil
}

// test runs the type's connectivity test. It only touches the stored status
// for enabled types without sync, whose test is the only health signal: for
// syncing types the status reflects the last sync.
func (m *Module) test(ctx context.Context, id string) (apitypes.OKMessage, error) {
	t, err := m.loadTarget(ctx, id)
	if err != nil {
		return apitypes.OKMessage{}, err
	}
	tctx, cancel := context.WithTimeout(ctx, testTimeout)
	defer cancel()
	res := m.execute(tctx, t, "test", testTimeout, func(ctx context.Context, r integrationsapi.Runner) (apitypes.OKMessage, error) {
		return r.Test(ctx)
	})
	if err := ctx.Err(); err != nil {
		return apitypes.OKMessage{}, err
	}
	if t.row.Enabled && !t.entry.def.SupportsSync {
		m.record(ctx, t, res, false)
	}
	m.auditRun(ctx, "integration.test", t.row, res, nil)
	return res, nil
}

// syncNow runs a sync on behalf of a user, or joins the one in flight.
func (m *Module) syncNow(ctx context.Context, id string) (apitypes.OKMessage, error) {
	row, err := getIntegration(ctx, m.pool, id, false)
	if err != nil {
		return apitypes.OKMessage{}, err
	}
	if m.reg.hidden(row.Type) {
		return apitypes.OKMessage{}, errIntegrationNotFound()
	}
	e, ok := m.reg.get(row.Type)
	switch {
	case !ok:
		return apitypes.OKMessage{}, errTypeUnavailable()
	case !e.def.SupportsSync:
		return apitypes.OKMessage{}, httpx.Conflict("This integration type does not synchronise")
	case !row.Enabled:
		return apitypes.OKMessage{}, httpx.Conflict("The integration is disabled: enable it to synchronise")
	}
	call, started := m.flights.start(id, func() apitypes.OKMessage { return m.runSync(id) })
	res, err := call.wait(ctx)
	if err != nil {
		// The client went away; the sync it triggered goes on and is
		// audited all the same.
		m.audit.Log(ctx, auditEntry("integration.sync", row, map[string]any{
			"joined_running_sync": !started, "outcome": "client disconnected before completion",
		}, false))
		return apitypes.OKMessage{}, err
	}
	m.auditRun(ctx, "integration.sync", row, res, map[string]any{"joined_running_sync": !started})
	return res, nil
}

// triggerSync starts a background sync unless one is in flight (scheduler).
func (m *Module) triggerSync(id string) bool {
	_, started := m.flights.start(id, func() apitypes.OKMessage { return m.runSync(id) })
	return started
}

// runSync performs one sync with fresh settings; it runs inside the flight
// group, detached from requests but bound to the server's lifetime.
func (m *Module) runSync(id string) apitypes.OKMessage {
	base := m.baseContext()
	select {
	case m.slots <- struct{}{}:
		defer func() { <-m.slots }()
	case <-base.Done():
		return apitypes.OKMessage{Message: "The server is shutting down"}
	}
	t, err := m.loadTarget(base, id)
	if err != nil {
		if e, ok := httpx.AsError(err); ok {
			return apitypes.OKMessage{Message: e.Message}
		}
		m.log.Warn("integrations: load integration for sync failed", "integration_id", id, "err", err)
		return apitypes.OKMessage{Message: "Internal error (see the server logs)"}
	}
	if !t.row.Enabled || !t.entry.def.SupportsSync {
		return apitypes.OKMessage{Message: "The integration is disabled"}
	}
	timeout := syncTimeout(t.row.SyncIntervalSeconds)
	ctx, cancel := context.WithTimeout(base, timeout)
	defer cancel()
	res := m.execute(ctx, t, "sync", timeout, func(ctx context.Context, r integrationsapi.Runner) (apitypes.OKMessage, error) {
		return r.Sync(ctx)
	})
	if base.Err() == nil {
		// A sync interrupted by shutdown is not a failure of the integration.
		m.record(base, t, res, true)
	}
	return res
}

// execute builds the runner and calls it, turning every failure (including
// panics) into a sanitised result.
func (m *Module) execute(ctx context.Context, t *runTarget, op string, timeout time.Duration,
	call func(context.Context, integrationsapi.Runner) (apitypes.OKMessage, error)) apitypes.OKMessage {
	if t.secretsErr != nil {
		m.log.Warn("integrations: stored secrets cannot be decrypted", "integration_id", t.row.ID, "op", op)
		return apitypes.OKMessage{Message: msgSecretsUnreadable}
	}
	red := newRedactor(t.inst.Secrets)
	res, err := m.invoke(ctx, t, red, call)
	if err == nil {
		return sanitizeResult(res, red)
	}
	msg := publicMessage(err, red)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		msg = fmt.Sprintf("Timed out after %s", timeout)
	}
	m.log.Warn("integrations: "+op+" failed", "integration_id", t.row.ID, "type", t.row.Type, "err", red.clean(logText(err)))
	return apitypes.OKMessage{Message: msg}
}

func (m *Module) invoke(ctx context.Context, t *runTarget, red redactor,
	call func(context.Context, integrationsapi.Runner) (apitypes.OKMessage, error)) (res apitypes.OKMessage, err error) {
	defer func() {
		if p := recover(); p != nil {
			m.log.Error("integrations: runner panic", "integration_id", t.row.ID, "type", t.row.Type,
				"panic", red.clean(fmt.Sprint(p)), "stack", string(debug.Stack()))
			err = errRunnerPanic
		}
	}()
	runner, err := t.entry.def.New(t.inst)
	if err != nil {
		return res, err
	}
	if runner == nil {
		return res, &publicError{msg: "Internal error (see the server logs)", cause: errors.New("integration type returned a nil runner")}
	}
	return call(ctx, runner)
}

// record persists a run outcome (see repository.recordRunResult).
func (m *Module) record(ctx context.Context, t *runTarget, res apitypes.OKMessage, sync bool) {
	rr := runResult{Status: statusOK, Synced: sync && res.OK}
	if !res.OK {
		rr.Status, rr.LastError = statusError, res.Message
	}
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()
	if _, err := m.repo.recordRunResult(wctx, t.row.ID, t.row.UpdatedAt, rr); err != nil {
		m.log.Error("integrations: record run result failed", "integration_id", t.row.ID, "err", err)
	}
}

// auditRun audits a user-triggered test or sync; a failed run is recorded as
// a failed action.
func (m *Module) auditRun(ctx context.Context, action string, x integrationRow, res apitypes.OKMessage, meta map[string]any) {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["ok"] = res.OK
	if !res.OK {
		meta["message"] = res.Message // already sanitised
	}
	m.audit.Log(ctx, auditEntry(action, x, meta, !res.OK))
}
