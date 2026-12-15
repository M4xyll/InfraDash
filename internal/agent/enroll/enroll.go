package enroll

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/infradash/infradash/internal/agent/collector"
	"github.com/infradash/infradash/internal/agent/config"
	"github.com/infradash/infradash/internal/agent/transport"
	"github.com/infradash/infradash/pkg/protocol"
)

// Timeouts.
const (
	factsTimeout  = 15 * time.Second
	enrollTimeout = 30 * time.Second
)

// FactsFunc collects what the agent tells the server about the host.
type FactsFunc func(ctx context.Context, cfg *config.Config) (collector.EnrollFacts, error)

// Deps are the replaceable collaborators of Run.
type Deps struct {
	Version   string // agent version
	UserAgent string
	Logger    *slog.Logger
	// Facts defaults to a collector built from the new config.
	Facts FactsFunc
	// HTTPClient replaces the transport's client (tests).
	HTTPClient *http.Client
}

// Result describes a successful enrollment (no secret).
type Result struct {
	ConfigPath string
	AgentID    string
	AssetID    string
	AssetName  string
	ServerURL  string
	// FactsWarning reports host facts that could not be collected (the
	// enrollment still succeeded with partial facts).
	FactsWarning error
}

// Run enrolls this host and writes the complete configuration.
func Run(ctx context.Context, o Options, d Deps) (*Result, error) {
	if o.ConfigPath == "" {
		o.ConfigPath = config.DefaultPath
	}
	log := d.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	if err := checkExisting(o.ConfigPath, o.Force); err != nil {
		return nil, err
	}
	cfg, err := buildConfig(o)
	if err != nil {
		return nil, err
	}
	// The token is single-use: make sure the secret it returns can be stored.
	if err := config.CheckWritable(o.ConfigPath); err != nil {
		return nil, err
	}

	facts, factsErr := collectFacts(ctx, cfg, d)
	if factsErr != nil {
		log.Warn("some host facts could not be collected", "err", factsErr)
	}
	req := &protocol.EnrollRequest{
		Token:           o.Token,
		Name:            strings.TrimSpace(o.Name),
		AgentVersion:    d.Version,
		ProtocolVersion: protocol.Version,
		Host:            facts.Host,
		MACAddresses:    nonNil(facts.MACAddresses),
		IPAddresses:     nonNil(facts.IPAddresses),
		Capabilities:    nonNil(facts.Capabilities),
	}

	client, err := transport.New(transport.Options{
		ServerURL: cfg.ServerURL, FingerprintSHA256: cfg.TLS.FingerprintSHA256, InsecureHTTP: cfg.TLS.InsecureHTTP,
		UserAgent: d.UserAgent, Timeout: enrollTimeout, HTTPClient: d.HTTPClient,
	})
	if err != nil {
		return nil, err
	}
	defer client.CloseIdleConnections()
	resp, err := client.Enroll(ctx, req)
	if err != nil {
		return nil, explain(err)
	}
	if err := applyResponse(cfg, resp); err != nil {
		return nil, err
	}
	if err := config.Save(o.ConfigPath, cfg); err != nil {
		// The secret is lost with this process; never print it. The admin
		// must revoke the half-created agent and use a new token.
		return nil, fmt.Errorf("enrolled as agent %s but the configuration could not be written (revoke this agent in the dashboard and enroll again with a new token): %w", cfg.AgentID, err)
	}
	return &Result{
		ConfigPath: o.ConfigPath, AgentID: cfg.AgentID, AssetID: cfg.AssetID, AssetName: cfg.AssetName,
		ServerURL: cfg.ServerURL, FactsWarning: factsErr,
	}, nil
}

// checkExisting refuses to replace an enrolled (or unreadable) config
// without --force.
func checkExisting(path string, force bool) error {
	if force {
		return nil
	}
	existing, _, err := config.Load(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("an existing configuration at %s cannot be read (%v); use --force to replace it", path, err)
	case existing.Enrolled():
		return fmt.Errorf("%w: %s", ErrAlreadyEnrolled, path)
	}
	return nil
}

// collectFacts gathers host facts with a bounded time.
func collectFacts(ctx context.Context, cfg *config.Config, d Deps) (collector.EnrollFacts, error) {
	ctx, cancel := context.WithTimeout(ctx, factsTimeout)
	defer cancel()
	if d.Facts != nil {
		return d.Facts(ctx, cfg)
	}
	c, err := collector.New(collector.Options{Config: cfg, UserAgent: d.UserAgent, Logger: d.Logger})
	if err != nil {
		return collector.EnrollFacts{}, err
	}
	defer c.Close()
	return c.EnrollFacts(ctx)
}

// applyResponse validates the server answer and stores the credentials.
func applyResponse(cfg *config.Config, resp *protocol.EnrollResponse) error {
	if _, err := uuid.Parse(resp.AgentID); err != nil || len(resp.AgentID) != 36 {
		return errors.New("enrollment failed: the server returned an invalid agent id")
	}
	if err := config.ValidateAgentToken(resp.AgentToken); err != nil {
		return fmt.Errorf("enrollment failed: the server returned an invalid agent token: %w", err)
	}
	cfg.AgentID, cfg.AgentToken = resp.AgentID, resp.AgentToken
	if _, err := uuid.Parse(resp.AssetID); err == nil && len(resp.AssetID) == 36 {
		cfg.AssetID = resp.AssetID
	}
	cfg.AssetName = cleanName(resp.AssetName)
	return nil
}

// cleanName drops control characters and bounds the length.
func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if len(s) > maxNameLen {
		cut := maxNameLen
		for cut > 0 && s[cut]&0xC0 == 0x80 { // never split a UTF-8 sequence
			cut--
		}
		s = s[:cut]
	}
	return s
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
