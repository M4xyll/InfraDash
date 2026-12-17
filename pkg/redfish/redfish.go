// Package redfish reads the power draw of a server from its BMC (iDRAC, iLO,
// XClarity, Supermicro, OpenBMC…) through the DMTF Redfish REST API.
//
// Only reading is implemented: the client walks /redfish/v1/Chassis, picks the
// first chassis that reports a power reading (or the configured one) and
// remembers where it found it, so later reads cost one request. Two schemas
// are understood, newest first:
//
//   - Chassis/{id}/EnvironmentMetrics → PowerWatts.Reading (Redfish 2020.4+);
//   - Chassis/{id}/Power → PowerControl[].PowerConsumedWatts (the older,
//     deprecated but still universal resource).
//
// The caller supplies the *http.Client: TLS verification or certificate
// pinning and the destination policy are its business.
package redfish

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

// maxBodyBytes bounds every response: Redfish resources are small, a larger
// body is not a BMC talking.
const maxBodyBytes = 1 << 20

var (
	// ErrAuthentication is returned when the BMC refuses the credentials.
	ErrAuthentication = errors.New("redfish: authentication failed (check the user name and password)")
	// ErrNoReading is returned when no chassis reports a power reading.
	ErrNoReading = errors.New("redfish: no chassis reports a power reading")
)

// Config locates and authenticates a Redfish service.
type Config struct {
	// BaseURL is the service root's scheme and authority, e.g.
	// "https://10.0.0.5" or "https://bmc.example:8443" (no path).
	BaseURL  string
	Username string
	Password string
	// ChassisID restricts the reading to one chassis (the last segment of
	// its @odata.id, e.g. "System.Embedded.1"); empty = first with a reading.
	ChassisID string
	// HTTPClient performs the requests (required).
	HTTPClient *http.Client
}

// Reading is one power reading.
type Reading struct {
	Watts float64
	// Chassis is the @odata.id of the chassis the reading comes from.
	Chassis string
	// Source is the resource that provided it: "EnvironmentMetrics" or "Power".
	Source string
}

// Client reads power from one service. It caches the resource the reading was
// found at; safe for concurrent use.
type Client struct {
	cfg  Config
	base *url.URL

	mu     sync.Mutex
	cached *location
}

// location is where a reading was found.
type location struct {
	chassis, path, source string
}

// New validates cfg and returns a client.
func New(cfg Config) (*Client, error) {
	if cfg.HTTPClient == nil {
		return nil, errors.New("redfish: an HTTP client is required")
	}
	u, err := url.Parse(strings.TrimRight(cfg.BaseURL, "/"))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" ||
		u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("redfish: base URL must be scheme://host[:port] without path or credentials")
	}
	u.Path = ""
	return &Client{cfg: cfg, base: u}, nil
}

// ReadPower returns the current power draw. A cached location that stops
// answering is forgotten and the chassis are walked again once.
func (c *Client) ReadPower(ctx context.Context) (Reading, error) {
	c.mu.Lock()
	loc := c.cached
	c.mu.Unlock()
	if loc != nil {
		r, err := c.readAt(ctx, *loc)
		if err == nil || errors.Is(err, ErrAuthentication) || ctx.Err() != nil {
			return r, err
		}
		c.mu.Lock()
		c.cached = nil
		c.mu.Unlock()
	}
	return c.discover(ctx)
}

// discover walks the chassis collection and caches the first reading found.
func (c *Client) discover(ctx context.Context) (Reading, error) {
	var coll struct {
		Members []odataRef `json:"Members"`
	}
	if err := c.get(ctx, "/redfish/v1/Chassis", &coll); err != nil {
		return Reading{}, err
	}
	var lastErr error
	matched := false
	for _, m := range coll.Members {
		if m.ID == "" || (c.cfg.ChassisID != "" && lastSegment(m.ID) != c.cfg.ChassisID) {
			continue
		}
		matched = true
		r, loc, err := c.readChassis(ctx, m.ID)
		if err == nil {
			c.mu.Lock()
			c.cached = &loc
			c.mu.Unlock()
			return r, nil
		}
		if errors.Is(err, ErrAuthentication) || ctx.Err() != nil {
			return Reading{}, err
		}
		lastErr = err
	}
	if c.cfg.ChassisID != "" && !matched {
		return Reading{}, fmt.Errorf("redfish: chassis %q not found", c.cfg.ChassisID)
	}
	if lastErr != nil && !errors.Is(lastErr, ErrNoReading) {
		return Reading{}, fmt.Errorf("%w (last error: %v)", ErrNoReading, lastErr)
	}
	return Reading{}, ErrNoReading
}

// readChassis tries the resources of one chassis, newest schema first.
func (c *Client) readChassis(ctx context.Context, chassis string) (Reading, location, error) {
	var ch struct {
		EnvironmentMetrics odataRef `json:"EnvironmentMetrics"`
		Power              odataRef `json:"Power"`
	}
	if err := c.get(ctx, chassis, &ch); err != nil {
		return Reading{}, location{}, err
	}
	candidates := []location{}
	if ch.EnvironmentMetrics.ID != "" {
		candidates = append(candidates, location{chassis, ch.EnvironmentMetrics.ID, sourceEnvironment})
	}
	if ch.Power.ID != "" {
		candidates = append(candidates, location{chassis, ch.Power.ID, sourcePower})
	}
	err := ErrNoReading
	for _, loc := range candidates {
		r, e := c.readAt(ctx, loc)
		if e == nil {
			return r, loc, nil
		}
		if errors.Is(e, ErrAuthentication) || ctx.Err() != nil {
			return Reading{}, location{}, e
		}
		err = e
	}
	return Reading{}, location{}, err
}

// Resources a reading can come from.
const (
	sourceEnvironment = "EnvironmentMetrics"
	sourcePower       = "Power"
)

// readAt reads the power at a known resource.
func (c *Client) readAt(ctx context.Context, loc location) (Reading, error) {
	var watts *float64
	switch loc.source {
	case sourceEnvironment:
		var em struct {
			PowerWatts *struct {
				Reading *float64 `json:"Reading"`
			} `json:"PowerWatts"`
		}
		if err := c.get(ctx, loc.path, &em); err != nil {
			return Reading{}, err
		}
		if em.PowerWatts != nil {
			watts = em.PowerWatts.Reading
		}
	case sourcePower:
		var p struct {
			PowerControl []struct {
				PowerConsumedWatts *float64 `json:"PowerConsumedWatts"`
			} `json:"PowerControl"`
		}
		if err := c.get(ctx, loc.path, &p); err != nil {
			return Reading{}, err
		}
		// The first control with a value is the chassis total; later entries,
		// when present, are subsets (per CPU, per zone) that must not be added.
		for _, pc := range p.PowerControl {
			if pc.PowerConsumedWatts != nil {
				watts = pc.PowerConsumedWatts
				break
			}
		}
	}
	if watts == nil || *watts < 0 {
		return Reading{}, ErrNoReading
	}
	return Reading{Watts: *watts, Chassis: loc.chassis, Source: loc.source}, nil
}

// odataRef is a navigation link.
type odataRef struct {
	ID string `json:"@odata.id"`
}

// get fetches a resource of the service (path from the service: it must stay
// on the configured host) and decodes it into dst.
func (c *Client) get(ctx context.Context, path string, dst any) error {
	if !strings.HasPrefix(path, "/redfish/") {
		return fmt.Errorf("redfish: unexpected resource path %q", truncate(path, 128))
	}
	u := *c.base
	u.Path = path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return fmt.Errorf("redfish: build request: %w", err)
	}
	req.SetBasicAuth(c.cfg.Username, c.cfg.Password)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("OData-Version", "4.0")
	resp, err := c.cfg.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("redfish: GET %s: %w", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
	if err != nil {
		return fmt.Errorf("redfish: GET %s: read body: %w", path, err)
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return ErrAuthentication
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("redfish: GET %s: HTTP %d", path, resp.StatusCode)
	case len(body) > maxBodyBytes:
		return fmt.Errorf("redfish: GET %s: response larger than %d KiB", path, maxBodyBytes>>10)
	}
	if err := json.Unmarshal(body, dst); err != nil {
		return fmt.Errorf("redfish: GET %s: invalid JSON", path)
	}
	return nil
}

func lastSegment(id string) string {
	id = strings.TrimRight(id, "/")
	if i := strings.LastIndexByte(id, '/'); i >= 0 {
		return id[i+1:]
	}
	return id
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
