package ddos

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/infradash/infradash/internal/server/apitypes"
	"github.com/infradash/infradash/internal/server/integrationsapi"
)

const (
	// maxOVHBlocks bounds the blocks read per sync (2 calls each).
	maxOVHBlocks = 64
	// ovhSyncTimeout bounds a whole sync.
	ovhSyncTimeout = 2 * time.Minute
)

func (m *Module) ovhTypeDef() integrationsapi.TypeDef {
	return integrationsapi.TypeDef{
		Type:     TypeOVH,
		Category: integrationsapi.CategoryDDoS,
		Name:     "OVHcloud Anti-DDoS (VAC)",
		Description: "Read the OVHcloud mitigation state of your IP blocks: attacks (auto-mitigation) " +
			"and permanently mitigated addresses. Create read-only credentials with GET rights on /ip and /ip/*.",
		Fields: []integrationsapi.Field{
			{Key: "endpoint", Label: "API endpoint", Type: integrationsapi.FieldSelect, Required: true, Default: "ovh-eu",
				Options: []integrationsapi.Option{
					{Value: "ovh-eu", Label: "OVHcloud Europe (eu.api.ovh.com)"},
					{Value: "ovh-ca", Label: "OVHcloud Canada (ca.api.ovh.com)"},
					{Value: "ovh-us", Label: "OVHcloud US (api.us.ovhcloud.com)"},
				}},
			{Key: "application_key", Label: "Application key", Type: integrationsapi.FieldString, Required: true},
			{Key: "application_secret", Label: "Application secret", Type: integrationsapi.FieldPassword, Required: true, Secret: true},
			{Key: "consumer_key", Label: "Consumer key", Type: integrationsapi.FieldPassword, Required: true, Secret: true},
			{Key: "ip_blocks", Label: "IP blocks", Type: integrationsapi.FieldStringList,
				Placeholder: "203.0.113.0/24",
				Help:        fmt.Sprintf("Blocks to monitor. Leave empty to monitor every public block of the account (up to %d).", maxOVHBlocks)},
		},
		SupportsSync:    true,
		SupportsWebhook: false,
		New: func(inst *integrationsapi.Instance) (integrationsapi.Runner, error) {
			return m.newOVHRunner(inst)
		},
		Validate: validateOVHConfig,
	}
}

// ovhRunner synchronises one OVH integration.
type ovhRunner struct {
	m        *Module
	id       string
	endpoint string
	client   *ovhClient
	blocks   []string // configured blocks (empty = list the account's)
}

func (m *Module) newOVHRunner(inst *integrationsapi.Instance) (*ovhRunner, error) {
	endpoint := inst.String("endpoint")
	if endpoint == "" {
		endpoint = "ovh-eu"
	}
	base, ok := m.ovhBaseURLs[endpoint]
	if !ok {
		return nil, errors.New("endpoint must be one of ovh-eu, ovh-ca, ovh-us")
	}
	appKey := strings.TrimSpace(inst.String("application_key"))
	appSecret, consumerKey := inst.Secret("application_secret"), inst.Secret("consumer_key")
	if appKey == "" || appSecret == "" || consumerKey == "" {
		return nil, errors.New("application_key, application_secret and consumer_key are required")
	}
	blocks, err := normalizeOVHBlocks(inst.StringList("ip_blocks"))
	if err != nil {
		return nil, fmt.Errorf("ip_blocks: %w", err)
	}
	return &ovhRunner{
		m: m, id: inst.ID, endpoint: endpoint, blocks: blocks,
		client: &ovhClient{
			base: base, appKey: appKey, appSecret: appSecret, consumerKey: consumerKey,
			http: m.ovhHTTP, now: m.now,
		},
	}, nil
}

// clockKey identifies a cached clock offset.
func (r *ovhRunner) clockKey() string { return r.id + "|" + r.client.base }

// ensureClock reuses a fresh offset or measures it.
func (r *ovhRunner) ensureClock(ctx context.Context, force bool) error {
	now := r.m.now()
	if !force {
		if d, ok := r.m.ovh.clock(r.clockKey(), now); ok {
			r.client.delta = d
			return nil
		}
	}
	d, err := r.client.syncClock(ctx)
	if err != nil {
		return err
	}
	r.m.ovh.setClock(r.clockKey(), d, now)
	return nil
}

// Test checks the clock endpoint then the credentials, without side effects.
func (r *ovhRunner) Test(ctx context.Context) (apitypes.OKMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*providerTimeout)
	defer cancel()
	if err := r.ensureClock(ctx, true); err != nil {
		return apitypes.OKMessage{OK: false, Message: "Cannot reach the OVH API: " + err.Error()}, nil
	}
	details := map[string]any{"endpoint": r.endpoint, "clock_offset_seconds": int64(r.client.delta / time.Second)}
	if len(r.blocks) > 0 {
		var ips []string
		if err := r.client.get(ctx, ipPath(r.blocks[0], "mitigation"), nil, &ips); err != nil {
			return apitypes.OKMessage{OK: false, Message: "OVH rejected the request: " + err.Error(), Details: details}, nil
		}
		details["ip_blocks"] = len(r.blocks)
		return apitypes.OKMessage{OK: true, Message: fmt.Sprintf("Connected to OVHcloud: %d configured block(s)", len(r.blocks)), Details: details}, nil
	}
	var all []string
	if err := r.client.get(ctx, "/ip", nil, &all); err != nil {
		return apitypes.OKMessage{OK: false, Message: "OVH rejected the request: " + err.Error(), Details: details}, nil
	}
	n := len(monitorableBlocks(all))
	details["ip_blocks"] = n
	return apitypes.OKMessage{OK: true, Message: fmt.Sprintf("Connected to OVHcloud: %d public IP block(s) visible", n), Details: details}, nil
}

// Sync reads the mitigation state of every block and stores it. When some
// blocks could not be read, what was read is stored but nothing is ended or
// removed (the picture is incomplete), and the sync reports an error.
func (r *ovhRunner) Sync(ctx context.Context) (apitypes.OKMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, ovhSyncTimeout)
	defer cancel()
	if err := r.ensureClock(ctx, false); err != nil {
		return apitypes.OKMessage{}, err
	}
	blocks, truncated, err := r.listBlocks(ctx)
	if err != nil {
		return apitypes.OKMessage{}, err
	}
	active, err := r.m.store.activeEventsByIP(ctx, r.id)
	if err != nil {
		r.m.log.Error("ddos: load active ovh events", "integration_id", r.id, "err", err)
		return apitypes.OKMessage{}, errors.New("loading the current attacks failed")
	}
	read, failures := r.readBlocks(ctx, blocks)
	now := r.m.now().UTC()
	obs, protected := buildOVHBatch(read, active, now)
	r.addPeaks(ctx, obs, active, now)

	complete := len(failures) == 0 && !truncated
	res, err := r.m.store.Apply(ctx, r.id, Batch{
		Events: obs, EndMissing: complete, Protected: protected, ReplaceProtected: complete,
	})
	if err != nil {
		r.m.log.Error("ddos: store ovh sync", "integration_id", r.id, "err", err)
		return apitypes.OKMessage{}, errors.New("storing the mitigation state failed")
	}
	if len(failures) > 0 {
		return apitypes.OKMessage{}, fmt.Errorf("%d of %d IP block(s) could not be read (%s)", len(failures), len(blocks), failures[0])
	}
	msg := fmt.Sprintf("%d block(s) read: %d active attack(s), %d started, %d ended", len(blocks), len(obs), res.Started, res.Ended)
	if truncated {
		msg += fmt.Sprintf(" (only the first %d blocks are monitored)", maxOVHBlocks)
	}
	return apitypes.OKMessage{OK: true, Message: msg}, nil
}

// listBlocks returns the configured blocks, or the account's public blocks.
func (r *ovhRunner) listBlocks(ctx context.Context) (blocks []string, truncated bool, err error) {
	if len(r.blocks) > 0 {
		return r.blocks, false, nil
	}
	var all []string
	if err := r.client.get(ctx, "/ip", nil, &all); err != nil {
		return nil, false, err
	}
	blocks = monitorableBlocks(all)
	if len(blocks) > maxOVHBlocks {
		return blocks[:maxOVHBlocks], true, nil
	}
	return blocks, false, nil
}
