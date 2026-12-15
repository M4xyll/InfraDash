package runner

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/agent/collector"
	"github.com/infradash/infradash/internal/agent/state"
	"github.com/infradash/infradash/internal/agent/transport"
	"github.com/infradash/infradash/pkg/protocol"
)

var slowConfig = protocol.AgentConfig{ReportIntervalSeconds: 30, InventoryIntervalSeconds: 600, CollectDocker: true, CollectProxmox: true}

func TestRunnerReportsAndAppliesServerConfig(t *testing.T) {
	pushed := protocol.AgentConfig{ReportIntervalSeconds: 30, InventoryIntervalSeconds: 600, CollectDocker: false, CollectProxmox: true}
	tr := newFakeTransport(func(n int, _ protocol.Report) (*protocol.ReportResponse, error) {
		if n == 1 {
			return &protocol.ReportResponse{Config: protocol.DefaultConfig}, nil
		}
		return &protocol.ReportResponse{Config: pushed, RequestInventory: n == 2}, nil
	})
	h := startRunner(t, tr, nil)

	r1 := tr.next(t)
	if r1.Inventory == nil || r1.Inventory.Host.Hostname != "host-h1" {
		t.Fatalf("startup inventory missing from the first report: %+v", r1.Inventory)
	}
	if r1.ProtocolVersion != protocol.Version || r1.AgentVersion != "1.2.3" || r1.Metrics.CPUPercent != 12.5 ||
		len(r1.Capabilities) != 1 || r1.Timestamp.IsZero() {
		t.Fatalf("report fields: %+v", r1)
	}
	if r2 := h.tick(t, 10*time.Second); r2.Inventory != nil {
		t.Fatal("inventory re-sent without reason")
	}
	// The new interval applies immediately; request_inventory and the docker
	// toggle start a collection whose result rides on the following report.
	if r3 := h.tick(t, 30*time.Second); r3.Inventory != nil {
		t.Fatal("inventory attached before it was collected")
	}
	h.waitInventoryReady(t, 2)
	if r4 := h.tick(t, 30*time.Second); r4.Inventory == nil {
		t.Fatal("requested inventory not sent")
	}
	h.col.mu.Lock()
	defer h.col.mu.Unlock()
	if got := h.col.invToggle[1]; got != (collector.Toggles{Docker: false, Proxmox: true}) {
		t.Fatalf("server toggles not applied to the collection: %+v", got)
	}
}

func TestRunnerChangeDetection(t *testing.T) {
	tr := newFakeTransport(func(int, protocol.Report) (*protocol.ReportResponse, error) {
		return &protocol.ReportResponse{Config: slowConfig}, nil
	})
	h := startRunner(t, tr, func(o *Options) { o.InitialConfig = &slowConfig })
	if tr.next(t).Inventory == nil {
		t.Fatal("startup inventory missing")
	}
	h.tick(t, 30*time.Second) // T+31
	h.tick(t, 30*time.Second) // T+61: change check launched
	h.waitInventoryReady(t, 2)
	if r := h.tick(t, 30*time.Second); r.Inventory != nil { // unchanged: dropped
		t.Fatal("unchanged inventory sent")
	}
	h.col.setHash("h2")
	h.tick(t, 30*time.Second) // T+121: second check launched
	h.waitInventoryReady(t, 3)
	r := h.tick(t, 30*time.Second)
	if r.Inventory == nil || r.Inventory.Host.Hostname != "host-h2" {
		t.Fatalf("changed inventory not sent: %+v", r.Inventory)
	}
}

func TestRunnerResendsWithoutInventoryOn413(t *testing.T) {
	tr := newFakeTransport(func(_ int, rep protocol.Report) (*protocol.ReportResponse, error) {
		if rep.Inventory != nil {
			return nil, &transport.APIError{StatusCode: http.StatusRequestEntityTooLarge, Code: "payload_too_large"}
		}
		return okResponse(0, rep)
	})
	h := startRunner(t, tr, nil)
	if first := tr.next(t); first.Inventory == nil {
		t.Fatal("first attempt should carry the inventory")
	}
	if retry := tr.next(t); retry.Inventory != nil || retry.Metrics.CPUPercent != 12.5 {
		t.Fatalf("retry must carry metrics only: %+v", retry.Inventory)
	}
	// Change checks with the same (refused) hash never retry it.
	for i := 0; i < 7; i++ {
		if r := h.tick(t, 10*time.Second); r.Inventory != nil {
			t.Fatalf("refused inventory re-sent at tick %d", i)
		}
	}
}

func TestRunnerUnauthorizedThenReenrolled(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	rejected := newFakeTransport(func(int, protocol.Report) (*protocol.ReportResponse, error) {
		return nil, &transport.APIError{StatusCode: http.StatusUnauthorized, Code: "unauthorized", Message: "agent revoked"}
	})
	accepted := newFakeTransport(nil)
	reloads := 0
	h := startRunner(t, rejected, func(o *Options) {
		o.StatePath = statePath
		o.Reload = func(context.Context) (*Credentials, error) {
			reloads++
			if reloads == 1 {
				return nil, nil // config unchanged
			}
			return &Credentials{Transport: accepted, AgentID: "agent-2", ServerURL: "https://dash.example.com"}, nil
		}
	})
	if r := rejected.next(t); r.Inventory == nil {
		t.Fatal("first report should carry the inventory")
	}
	if d := h.waitDelay(t); d != slowRetryInterval {
		t.Fatalf("delay after 401 = %v", d)
	}
	st, err := state.Load(statePath)
	if err != nil || st == nil || st.LastSuccess || !strings.Contains(st.LastError, "401") {
		t.Fatalf("state after 401 = %+v, %v", st, err)
	}

	h.clock.Advance(slowRetryInterval)
	if r := rejected.next(t); r.Inventory == nil { // reload #1: unchanged, still rejected
		t.Fatal("pending inventory dropped while unauthorized")
	}
	if d := h.waitDelay(t); d != slowRetryInterval {
		t.Fatalf("retry delay = %v", d)
	}
	h.clock.Advance(slowRetryInterval)
	r := accepted.next(t) // reload #2: new credentials
	if r.Inventory == nil {
		t.Fatal("the inventory pending since the 401 must be delivered on recovery")
	}
	if d := h.waitDelay(t); d != 10*time.Second {
		t.Fatalf("normal interval not restored: %v", d)
	}
	st, _ = state.Load(statePath)
	if st == nil || !st.LastSuccess || st.AgentID != "agent-2" || st.LastInventoryAt == nil {
		t.Fatalf("state after recovery = %+v", st)
	}
}

func TestRunnerBackoffKeepsInventory(t *testing.T) {
	tr := newFakeTransport(func(n int, rep protocol.Report) (*protocol.ReportResponse, error) {
		if n <= 2 {
			return nil, errors.New("dial tcp 192.0.2.1:443: connect: connection refused")
		}
		return okResponse(n, rep)
	})
	h := startRunner(t, tr, nil)
	if tr.next(t).Inventory == nil {
		t.Fatal("first attempt should carry the inventory")
	}
	if r := h.tick(t, time.Second); r.Inventory == nil {
		t.Fatal("inventory dropped after a network failure")
	}
	if r := h.tick(t, 2*time.Second); r.Inventory == nil {
		t.Fatal("inventory not delivered by the first successful report")
	}
	if r := h.tick(t, 10*time.Second); r.Inventory != nil {
		t.Fatal("inventory sent twice")
	}
}

func TestRunnerHonoursRetryAfter(t *testing.T) {
	tr := newFakeTransport(func(n int, rep protocol.Report) (*protocol.ReportResponse, error) {
		if n == 1 {
			return nil, &transport.RateLimitedError{RetryAfter: 45 * time.Second}
		}
		return okResponse(n, rep)
	})
	h := startRunner(t, tr, nil)
	tr.next(t)
	if r := h.tick(t, 45*time.Second); r.Inventory == nil {
		t.Fatal("inventory lost after a 429")
	}
}

func TestRunnerSlowRetryOnUnsupportedProtocol(t *testing.T) {
	tr := newFakeTransport(func(int, protocol.Report) (*protocol.ReportResponse, error) {
		return nil, &transport.APIError{StatusCode: http.StatusUpgradeRequired, Code: "unsupported_protocol"}
	})
	h := startRunner(t, tr, nil)
	tr.next(t)
	if d := h.waitDelay(t); d != slowRetryInterval {
		t.Fatalf("delay after 426 = %v", d)
	}
}

func TestRunnerGracefulShutdownFlushesState(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	h := startRunner(t, newFakeTransport(nil), func(o *Options) { o.StatePath = statePath })
	h.tr.next(t)
	h.waitDelay(t)
	h.cancel()
	select {
	case err := <-h.done:
		if err != nil {
			t.Fatalf("Run = %v", err)
		}
		h.done <- nil // let the cleanup observe the stop too
	case <-time.After(5 * time.Second):
		t.Fatal("runner did not stop on cancellation")
	}
	st, err := state.Load(statePath)
	if err != nil || st == nil || !st.LastSuccess || st.LastInventoryAt == nil || st.ServerConfig == nil ||
		st.AgentID != "agent-1" || st.Version != "1.2.3" {
		t.Fatalf("state = %+v, %v", st, err)
	}
}

func TestNewRequiresDependencies(t *testing.T) {
	if _, err := New(Options{}); err == nil {
		t.Fatal("missing collector/transport accepted")
	}
}
