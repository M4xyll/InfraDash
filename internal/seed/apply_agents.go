package seed

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
)

func (s *Seeder) seedServerAgents(ctx context.Context) error {
	return s.enrollHosts(ctx, func(h agentHost) bool { return h.Server != nil })
}

func (s *Seeder) seedVMAgents(ctx context.Context) error {
	return s.enrollHosts(ctx, func(h agentHost) bool { return h.VM != nil })
}

// enrollHosts enrolls a fake agent on every selected host, with a token
// bound to the asset (the way an operator installs an agent on a known
// machine), then sends its first report with the full inventory.
func (s *Seeder) enrollHosts(ctx context.Context, want func(agentHost) bool) error {
	n := 0
	for _, h := range s.P.AgentHosts() {
		if !want(h) {
			continue
		}
		if _, err := s.EnsureAgent(ctx, h, true); err != nil {
			return err
		}
		n++
	}
	s.Log("  %d agents enrolled and reporting", n)
	return nil
}

// EnsureAgent returns a working agent for h: the saved credentials when the
// server still accepts them, else a fresh enrollment (revoking an agent left
// on the asset). The first report always carries the inventory.
func (s *Seeder) EnsureAgent(ctx context.Context, h agentHost, inventory bool) (*FakeAgent, error) {
	assetID := s.id(h.Host.Key)
	if assetID == "" {
		return nil, fmt.Errorf("agent %s: asset not found on the server", h.Host.Name)
	}
	if cred, ok := s.St.Agents[h.Host.Key]; ok && cred.AssetID == assetID {
		a, err := NewFakeAgent(s.C.BaseURL(), s.InsecureHTTP, h, cred)
		if err != nil {
			return nil, err
		}
		err = a.Send(ctx, s.P, s.reportTime(), s.Now, nil, inventory)
		if err == nil {
			s.hb.add(a)
			return a, nil
		}
		if !IsUnauthorized(err) {
			return nil, fmt.Errorf("agent %s: %w", h.Host.Name, err)
		}
		s.Log("  saved credentials of %s were refused, enrolling again", h.Host.Name)
	}
	if err := s.revokeAgentOf(ctx, assetID); err != nil {
		return nil, err
	}
	var tok struct {
		Secret string `json:"secret"`
	}
	if err := s.post(ctx, "/agents/enrollment-tokens", map[string]any{
		"name": "demo: " + h.Host.Name, "asset_id": assetID, "max_uses": 1, "expires_in_hours": 1,
	}, &tok); err != nil {
		return nil, fmt.Errorf("enrollment token for %s: %w", h.Host.Name, err)
	}
	cred, err := Enroll(ctx, s.C.BaseURL(), s.InsecureHTTP, s.P, h, tok.Secret, s.Now, s.Log)
	if err != nil {
		return nil, err
	}
	s.St.Agents[h.Host.Key] = cred
	a, err := NewFakeAgent(s.C.BaseURL(), s.InsecureHTTP, h, cred)
	if err != nil {
		return nil, err
	}
	if err := a.Send(ctx, s.P, s.reportTime(), s.Now, nil, true); err != nil {
		return nil, fmt.Errorf("first report of %s: %w", h.Host.Name, err)
	}
	s.hb.add(a)
	return a, nil
}

// reportTime is the time used for metric values of an immediate report.
func (s *Seeder) reportTime() time.Time { return time.Now().UTC() }

// revokeAgentOf revokes the active agent of an asset, if any, so a new one
// can enroll (the server allows one active agent per asset).
func (s *Seeder) revokeAgentOf(ctx context.Context, assetID string) error {
	var a apiAsset
	if err := s.C.Do(ctx, http.MethodGet, "/assets/"+assetID, nil, &a); err != nil {
		return err
	}
	if a.Agent == nil || !strings.EqualFold(a.Agent.Status, "active") {
		return nil
	}
	return s.post(ctx, "/agents/"+a.Agent.ID+"/revoke", nil, nil)
}
