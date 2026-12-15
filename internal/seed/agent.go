package seed

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/infradash/infradash/internal/agent/transport"
	"github.com/infradash/infradash/pkg/protocol"
)

// FakeAgent impersonates infradash-agent on one host of the plan, using the
// agent's own transport (gzip bodies, bearer token, typed errors) against
// the real agent API.
type FakeAgent struct {
	H             agentHost
	Cred          AgentCred
	tc            *transport.Client
	Interval      time.Duration
	NeedInventory bool
}

func newTransport(server, token string, insecureHTTP bool) (*transport.Client, error) {
	return transport.New(transport.Options{
		ServerURL: server, AgentToken: token, InsecureHTTP: insecureHTTP,
		UserAgent: "infradash-agent/" + AgentVersion + " (infradash-seed)", Timeout: 30 * time.Second,
	})
}

// NewFakeAgent builds an agent from saved credentials.
func NewFakeAgent(server string, insecureHTTP bool, h agentHost, cred AgentCred) (*FakeAgent, error) {
	tc, err := newTransport(server, cred.Token, insecureHTTP)
	if err != nil {
		return nil, err
	}
	return &FakeAgent{H: h, Cred: cred, tc: tc, Interval: protocol.DefaultReportSeconds * time.Second, NeedInventory: true}, nil
}

// Enroll exchanges an enrollment token for agent credentials, waiting when
// the per-IP enrollment rate limit (10/min) is reached.
func Enroll(ctx context.Context, server string, insecureHTTP bool, p *Plan, h agentHost, enrollToken string,
	anchor time.Time, logf func(string, ...any)) (AgentCred, error) {
	tc, err := newTransport(server, "", insecureHTTP)
	if err != nil {
		return AgentCred{}, err
	}
	req := p.EnrollRequest(h, enrollToken, anchor)
	for attempt := 0; ; attempt++ {
		resp, err := tc.Enroll(ctx, req)
		var rl *transport.RateLimitedError
		if errors.As(err, &rl) && attempt < 20 {
			wait := max(rl.RetryAfter, time.Second)
			logf("  enrollment rate limit reached, waiting %s", wait.Round(time.Second))
			if err := sleepCtx(ctx, wait); err != nil {
				return AgentCred{}, err
			}
			continue
		}
		if err != nil {
			return AgentCred{}, fmt.Errorf("enroll %s: %w", h.Host.Name, err)
		}
		return AgentCred{AssetID: resp.AssetID, AgentID: resp.AgentID, Token: resp.AgentToken}, nil
	}
}

// Send posts one report at t (with the inventory when asked to or when the
// server requested it) and applies the configuration the server returns.
func (a *FakeAgent) Send(ctx context.Context, p *Plan, t, anchor time.Time, boost Boost, inventory bool) error {
	rep := p.Report(a.H, t, anchor, boost)
	if inventory || a.NeedInventory {
		rep.Inventory = p.Inventory(a.H, anchor)
	}
	resp, err := a.tc.Report(ctx, rep)
	if err != nil {
		return err
	}
	if rep.Inventory != nil {
		a.NeedInventory = false
	}
	if resp.RequestInventory {
		a.NeedInventory = true
	}
	if s := resp.Config.ReportIntervalSeconds; s >= 5 {
		a.Interval = time.Duration(s) * time.Second
	}
	return nil
}

// IsUnauthorized reports whether a report failed because the agent token
// is no longer valid (revoked or deleted agent).
func IsUnauthorized(err error) bool { return errors.Is(err, transport.ErrUnauthorized) }

// IsRateLimited reports whether a report was rate limited.
func IsRateLimited(err error) bool { return errors.Is(err, transport.ErrRateLimited) }
