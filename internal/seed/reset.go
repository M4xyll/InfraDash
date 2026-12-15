package seed

import (
	"context"
	"net/http"
	"strings"
)

// Reset deletes the demo dataset through the API: what the plan names
// (taken from the large plan, a superset of the smaller ones) plus the demo
// integration, layout, enrollment tokens, users and kiosk token. Children,
// agents, addresses, allocations, jobs, results and metrics go with their
// parents. Other data of the instance is left alone, but anything named
// like a demo entity is deleted: run it on demo instances only.
func Reset(ctx context.Context, c *Client, seed uint64, logf func(string, ...any)) error {
	p, err := Build(seed, SizeLarge)
	if err != nil {
		return err
	}
	r := resetter{c: c, logf: logf}
	r.deleteNamed(ctx, "/topology/layouts", "/topology/layouts/", false, set(layoutName))
	r.deleteNamed(ctx, "/integrations", "/integrations/", false, set(webhookIntegrationName))
	r.deleteNamed(ctx, "/monitors", "/monitors/", true, names(p.Monitors, func(m Monitor) string { return m.Name }))
	r.deleteNamed(ctx, "/backups/targets", "/backups/targets/", true, names(p.Targets, func(t BackupTarget) string { return t.Name }))
	r.deleteNamed(ctx, "/assets?kind=server", "/assets/", true, names(p.Servers, func(s Server) string { return s.Name }))
	r.deleteHostlessPools(ctx, p)
	r.deleteNamed(ctx, "/locations", "/locations/", true, names(p.Locations, func(l Location) string { return l.Name }))
	r.deleteSubnets(ctx, p)
	r.deleteEnrollmentTokens(ctx)
	r.deleteUsers(ctx, p)
	r.revokeKiosk(ctx)
	if r.err != nil {
		return r.err
	}
	logf("✔ demo data deleted (%d objects)", r.n)
	return nil
}

type resetter struct {
	c    *Client
	logf func(string, ...any)
	n    int
	err  error
}

type named struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	CIDR     string  `json:"cidr"`
	Username string  `json:"username"`
	Asset    *idRef  `json:"asset"`
	Revoked  *string `json:"revoked_at"`
}

func set(v ...string) map[string]bool {
	out := map[string]bool{}
	for _, s := range v {
		out[s] = true
	}
	return out
}

func names[T any](list []T, name func(T) string) map[string]bool {
	out := map[string]bool{}
	for _, x := range list {
		out[name(x)] = true
	}
	return out
}

func (r *resetter) list(ctx context.Context, path string, paged bool) []named {
	if r.err != nil {
		return nil
	}
	var items []named
	var err error
	if paged {
		items, err = ListAll[named](ctx, r.c, path)
	} else {
		items, err = Items[named](ctx, r.c, path)
	}
	if err != nil {
		r.err = err
	}
	return items
}

func (r *resetter) delete(ctx context.Context, path string) {
	if r.err != nil {
		return
	}
	err := r.c.Do(ctx, http.MethodDelete, path, nil, nil)
	switch {
	case err == nil:
		r.n++
	case IsStatus(err, http.StatusNotFound): // gone with its parent
	default:
		r.err = err
	}
}

func (r *resetter) deleteNamed(ctx context.Context, list, item string, paged bool, want map[string]bool) {
	for _, x := range r.list(ctx, list, paged) {
		if want[x.Name] {
			r.delete(ctx, item+x.ID)
		}
	}
}

// deleteHostlessPools deletes the demo's shared pools; pools on a host went
// with the servers ("local" or "local-lvm" on other hosts stay).
func (r *resetter) deleteHostlessPools(ctx context.Context, p *Plan) {
	want := map[string]bool{}
	for _, x := range p.Pools {
		if x.Host == "" {
			want[x.Name] = true
		}
	}
	for _, x := range r.list(ctx, "/storage/pools", true) {
		if x.Asset == nil && want[x.Name] {
			r.delete(ctx, "/storage/pools/"+x.ID)
		}
	}
}

func (r *resetter) deleteSubnets(ctx context.Context, p *Plan) {
	cidrs := names(p.Subnets, func(s Subnet) string { return s.CIDR })
	for _, x := range r.list(ctx, "/ipam/subnets", true) {
		if cidrs[x.CIDR] {
			r.delete(ctx, "/ipam/subnets/"+x.ID)
		}
	}
}

func (r *resetter) deleteEnrollmentTokens(ctx context.Context) {
	for _, x := range r.list(ctx, "/agents/enrollment-tokens", false) {
		if strings.HasPrefix(x.Name, "demo: ") {
			r.delete(ctx, "/agents/enrollment-tokens/"+x.ID)
		}
	}
}

func (r *resetter) deleteUsers(ctx context.Context, p *Plan) {
	want := names(p.Users, func(u User) string { return strings.ToLower(u.Username) })
	for _, x := range r.list(ctx, "/users", true) {
		if want[strings.ToLower(x.Username)] {
			r.delete(ctx, "/users/"+x.ID)
		}
	}
}

func (r *resetter) revokeKiosk(ctx context.Context) {
	for _, x := range r.list(ctx, "/tokens", false) {
		if x.Name == kioskTokenName && x.Revoked == nil {
			r.delete(ctx, "/tokens/"+x.ID)
		}
	}
}
