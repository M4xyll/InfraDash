package seed

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Seeder applies a plan to a server.
type Seeder struct {
	C     *Client
	P     *Plan
	St    *State
	Now   time.Time // anchor of the dataset (history ends here)
	Log   func(format string, args ...any)
	ids   map[string]string // plan key → server id
	roles map[string]string // role name → id
	// InsecureHTTP lets the fake agents report over plain http.
	InsecureHTTP bool
	hb           *heartbeat // set while StartHeartbeat runs
}

// NewSeeder prepares a seeder; the client must be authenticated.
func NewSeeder(c *Client, p *Plan, st *State, log func(string, ...any)) *Seeder {
	if log == nil {
		log = func(string, ...any) {}
	}
	// The client already applied the plain-http policy (loopback or
	// --insecure-http): the agents' transport must follow it.
	return &Seeder{C: c, P: p, St: st, Now: time.Now().UTC().Truncate(time.Second), Log: log,
		ids: map[string]string{}, roles: map[string]string{}, InsecureHTTP: strings.HasPrefix(c.BaseURL(), "http://")}
}

// markerLocation is the location whose presence means "already seeded".
const markerLocation = "Paris DC"

// Seeded reports whether the instance already holds the demo dataset.
func (s *Seeder) Seeded(ctx context.Context) (bool, error) {
	locs, err := ListAll[apiNamed](ctx, s.C, "/locations?q="+url.QueryEscape(markerLocation))
	if err != nil {
		return false, err
	}
	for _, l := range locs {
		if l.Name == markerLocation {
			return true, nil
		}
	}
	return false, nil
}

// Seed creates the whole dataset through the API. The order follows the
// dependencies: inventories need the subnets (to record addresses) and
// create the VMs whose own agents, allocations, jobs and monitors follow.
func (s *Seeder) Seed(ctx context.Context) error {
	s.St.Server, s.St.Seed, s.St.Size, s.St.SeededAt = s.C.BaseURL(), s.P.Seed, s.P.Size, s.Now
	steps := []struct {
		name string
		fn   func(context.Context) error
	}{
		{"users and kiosk token", s.seedAccess},
		{"locations", s.seedLocations},
		{"servers", s.seedServers},
		{"subnets", s.seedSubnets},
		{"manual addresses", s.seedAddresses},
		{"customer VPS/VDS", s.seedManualVMs},
		{"server agents", s.seedServerAgents},
		{"discovered VMs", s.seedDiscoveredVMs},
		{"address allocations", s.seedAllocations},
		{"VM agents", s.seedVMAgents},
		{"storage", s.seedStorage},
		{"backups", s.seedBackups},
		{"monitors", s.seedMonitors},
		{"anti-DDoS", s.seedDDoS},
		{"topology layout", s.seedLayout},
	}
	for _, st := range steps {
		start := time.Now()
		if err := st.fn(ctx); err != nil {
			return fmt.Errorf("%s: %w", st.name, err)
		}
		s.Log("✔ %s (%s)", st.name, time.Since(start).Round(time.Millisecond))
	}
	return nil
}

// id returns the server id of a plan key ("" when unknown).
func (s *Seeder) id(key string) string { return s.ids[key] }

// idPtr returns a pointer to the id of key, nil for "" or unknown keys.
func (s *Seeder) idPtr(key string) *string {
	if v := s.ids[key]; v != "" {
		return &v
	}
	return nil
}

func (s *Seeder) post(ctx context.Context, path string, in, out any) error {
	return s.C.Do(ctx, http.MethodPost, path, in, out)
}

func (s *Seeder) patch(ctx context.Context, path string, in, out any) error {
	return s.C.Do(ctx, http.MethodPatch, path, in, out)
}

// ResolveIDs maps every plan entity to its id on the server (live mode and
// history backfill on an already seeded instance).
func (s *Seeder) ResolveIDs(ctx context.Context) error {
	locs, err := ListAll[apiNamed](ctx, s.C, "/locations")
	if err != nil {
		return err
	}
	for _, l := range locs {
		for _, pl := range s.P.Locations {
			if pl.Name == l.Name {
				s.ids["loc:"+pl.Key] = l.ID
			}
		}
	}
	assets, err := ListAll[apiAsset](ctx, s.C, "/assets?sort=name")
	if err != nil {
		return err
	}
	byName := map[string]apiAsset{}
	for _, a := range assets {
		if a.Kind != "container" {
			byName[a.Kind+":"+a.Name] = a
		}
	}
	for _, sv := range s.P.Servers {
		if a, ok := byName["server:"+sv.Name]; ok {
			s.ids[sv.Key] = a.ID
		}
	}
	for _, v := range s.P.VMs {
		if a, ok := byName["vm:"+v.Name]; ok {
			s.ids[v.Key] = a.ID
		}
	}
	// Containers are named after the Docker container, unique per host.
	for _, a := range assets {
		if a.Kind != "container" || a.ParentID == nil {
			continue
		}
		for _, c := range s.P.Containers {
			if c.Name == a.Name && s.ids[c.Host] == *a.ParentID {
				s.ids[c.Key] = a.ID
			}
		}
	}
	monitors, err := ListAll[apiNamed](ctx, s.C, "/monitors")
	if err != nil {
		return err
	}
	for _, m := range monitors {
		s.ids["mon:"+m.Name] = m.ID
	}
	return nil
}

// IDs returns the plan key → server id map (after Seed or ResolveIDs).
func (s *Seeder) IDs() map[string]string { return s.ids }
