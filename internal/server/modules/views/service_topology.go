package views

import (
	"context"
	"net/url"
	"strings"

	"github.com/infradash/infradash/internal/server/httpx"
)

// Values accepted by the include query parameter of GET /topology/graph.
const (
	includeContainers = "containers"
	includeBackups    = "backups"
	includeStorage    = "storage"
)

// parseGraphOptions reads include (comma-separated, unknown values rejected)
// and location_id.
func parseGraphOptions(q url.Values) (graphOptions, error) {
	var opts graphOptions
	for _, part := range strings.Split(q.Get("include"), ",") {
		switch strings.TrimSpace(part) {
		case "":
		case includeContainers:
			opts.Containers = true
		case includeBackups:
			opts.Backups = true
		case includeStorage:
			opts.Storage = true
		default:
			return graphOptions{}, httpx.FieldError("include",
				"must be a comma-separated list of: containers, backups, storage")
		}
	}
	if raw := q.Get("location_id"); raw != "" {
		id, err := parseUUID(raw)
		if err != nil {
			return graphOptions{}, httpx.FieldError("location_id", "must be a valid UUID")
		}
		opts.LocationID = id
	}
	return opts, nil
}

// topologyGraph loads and assembles the topology graph.
func (m *Module) topologyGraph(ctx context.Context, opts graphOptions) (TopologyGraph, error) {
	in, err := loadGraphInput(ctx, m.pool, opts)
	if err != nil {
		return TopologyGraph{}, err
	}
	if opts.LocationID != "" && !hasLocation(in.Locations, opts.LocationID) {
		return TopologyGraph{}, httpx.NotFound("Location")
	}
	return buildGraph(in, opts, m.live.Get, m.now()), nil
}

func hasLocation(locations []graphLocation, id string) bool {
	for _, l := range locations {
		if l.ID == id {
			return true
		}
	}
	return false
}
