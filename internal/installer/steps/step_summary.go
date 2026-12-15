package steps

import (
	"context"
	"net/url"
	"strings"
)

func summaryStep() Step {
	return Step{
		ID:       StepSummary,
		Title:    "Summary",
		Weight:   0.5,
		Describe: func(*Context) string { return "Show the asset and its dashboard link" },
		Run:      runSummary,
	}
}

func runSummary(ctx context.Context, c *Context) error {
	r := &c.Result
	st := c.Status
	if st.AssetID == "" {
		if s, err := c.agent().status(ctx); err == nil {
			st = s
		}
	}
	if v, err := c.agent().version(ctx); err == nil {
		r.AgentVersion = v.Version
	}
	r.AgentID = st.AgentID
	r.AssetID = st.AssetID
	r.AssetName = firstNonEmpty(st.AssetName, c.Options.Name, c.Env.Hostname)
	r.ServerURL = firstNonEmpty(c.Options.ServerURL, st.ServerURL)
	r.DashboardURL = DashboardURL(r.ServerURL, r.AssetID)
	r.KeptEnroll = !c.NeedsEnrollment()
	r.DockerAccess = c.DockerGranted
	r.Proxmox = c.ProxmoxToken != nil
	return nil
}

// DashboardURL returns <server>/assets/<asset_id> ("" when unknown).
func DashboardURL(server, assetID string) string {
	if server == "" || assetID == "" {
		return ""
	}
	return strings.TrimRight(server, "/") + "/assets/" + url.PathEscape(assetID)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
