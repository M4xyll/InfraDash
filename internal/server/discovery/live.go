package discovery

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/events"
	"github.com/infradash/infradash/pkg/protocol"
)

// knownGuest is a guest/container asset placed under the reporting asset.
type knownGuest struct {
	ID    string
	Ref   string
	Kind  string
	State string
	// OwnAgent is true when an agent inside the guest is online: its own
	// reports are then the guest's metric source, so the hypervisor's view
	// does not alternate with it in the live cache and history.
	OwnAgent bool
}

// guestSample is one metric_samples row in a jsonb_to_recordset batch.
type guestSample struct {
	AssetID  string   `json:"asset_id"`
	CPUPct   *float64 `json:"cpu_pct"`
	MemUsed  int64    `json:"mem_used"`
	MemTotal *int64   `json:"mem_total"`
	NetRx    int64    `json:"net_rx_bps"`
	NetTx    int64    `json:"net_tx_bps"`
	Uptime   int64    `json:"uptime_s"`
}

// stateChange is a discovered_state update in a jsonb_to_recordset batch.
type stateChange struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

// latestReports keeps one report per reference (the last one wins), keyed by
// the stored reference: host-local ones (docker:) namespaced with the
// reporting asset id, like inventories store them.
func latestReports(reporterID string, reports []protocol.GuestReport) (map[string]protocol.GuestReport, []string) {
	byRef := make(map[string]protocol.GuestReport, len(reports))
	refs := make([]string, 0, len(reports))
	for _, g := range reports {
		ref := clean(g.ExternalRef, maxShortLen)
		if ref == "" {
			continue
		}
		ref = protocol.NamespacedRef(reporterID, ref)
		if _, dup := byRef[ref]; !dup {
			refs = append(refs, ref)
		}
		byRef[ref] = g
	}
	return byRef, refs
}

// sampleOf converts a guest report: cpu_percent is stored as reported
// (relative to one core, may exceed 100 for containers); every *_bps value
// is already in bits/s.
func sampleOf(assetID string, g protocol.GuestReport) guestSample {
	return guestSample{
		AssetID: assetID, CPUPct: finite(g.CPUPercent), MemUsed: i64(g.MemoryUsed),
		MemTotal: optI64(g.MemoryTotal), NetRx: i64(g.NetRxBps), NetTx: i64(g.NetTxBps),
		Uptime: i64(g.UptimeSeconds),
	}
}

// liveOf is the live-cache / metrics.live view of a sample.
func liveOf(s guestSample, ts time.Time) events.LiveMetrics {
	memUsed, rx, tx := s.MemUsed, s.NetRx, s.NetTx
	return events.LiveMetrics{
		AssetID: s.AssetID, TS: ts, CPUPct: s.CPUPct, MemUsed: &memUsed, MemTotal: s.MemTotal,
		NetRxBps: &rx, NetTxBps: &tx,
	}
}

// guestReportOutcome is what a committed ApplyGuestReports publishes.
type guestReportOutcome struct {
	live    []events.LiveMetrics
	changes *changeSet
}

func (r *Reconciler) applyGuestReports(ctx context.Context, reportingAssetID string, reports []protocol.GuestReport, at time.Time) error {
	if err := validateID(reportingAssetID); err != nil {
		return err
	}
	byRef, refs := latestReports(reportingAssetID, reports)
	if len(refs) == 0 {
		return nil
	}
	if at.IsZero() {
		at = time.Now()
	}
	ts := at.UTC().Truncate(time.Second)
	var out *guestReportOutcome
	var err error
	// A container deleted by a concurrent inventory makes the sample insert
	// fail its foreign key: one retry re-reads the mapping without it.
	for attempt := 0; attempt < 2; attempt++ {
		err = db.WithTx(ctx, r.db, func(tx pgx.Tx) error {
			var txErr error
			out, txErr = writeGuestReports(ctx, tx, reportingAssetID, byRef, refs, ts)
			return txErr
		})
		if err == nil || !db.IsForeignKeyViolation(err) {
			break
		}
	}
	if err != nil {
		return err
	}
	for _, lm := range out.live {
		if r.live != nil {
			r.live.Set(lm)
		}
		if r.bus != nil {
			r.bus.Publish(events.MetricsLive, lm)
		}
	}
	r.publish(out.changes)
	return nil
}

// writeGuestReports maps the references to the reporter's guests (only
// assets placed under it: an agent cannot write metrics for other hosts'
// guests), inserts the samples (except for guests whose own agent is online)
// and updates changed discovered states.
func writeGuestReports(ctx context.Context, tx pgx.Tx, parentID string, byRef map[string]protocol.GuestReport,
	refs []string, ts time.Time) (*guestReportOutcome, error) {
	known, err := knownGuests(ctx, tx, parentID, refs)
	if err != nil {
		return nil, err
	}
	out := &guestReportOutcome{live: make([]events.LiveMetrics, 0, len(known)), changes: newChangeSet()}
	if len(known) == 0 {
		return out, nil
	}
	samples := make([]guestSample, 0, len(known))
	var changes []stateChange
	kinds := map[string]string{}
	for _, k := range known {
		g := byRef[k.Ref]
		if !k.OwnAgent {
			s := sampleOf(k.ID, g)
			samples = append(samples, s)
			out.live = append(out.live, liveOf(s, ts))
		}
		if st := clean(g.State, maxStateLen); st != "" && st != k.State {
			changes = append(changes, stateChange{ID: k.ID, State: st})
			kinds[k.ID] = k.Kind
		}
	}
	if err := insertSamples(ctx, tx, samples, ts); err != nil {
		return nil, err
	}
	if len(changes) == 0 {
		return out, nil
	}
	ids, err := updateStates(ctx, tx, changes)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		out.changes.update(id, kinds[id])
	}
	return out, nil
}

func insertSamples(ctx context.Context, tx pgx.Tx, samples []guestSample, ts time.Time) error {
	if len(samples) == 0 {
		return nil
	}
	payload, err := jsonParam(samples)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO metric_samples (asset_id, ts, cpu_pct, mem_used, mem_total, net_rx_bps, net_tx_bps, uptime_s)
		SELECT x.asset_id, $1, x.cpu_pct, x.mem_used, x.mem_total, x.net_rx_bps, x.net_tx_bps, x.uptime_s
		FROM jsonb_to_recordset($2::jsonb) AS x(asset_id uuid, cpu_pct real, mem_used bigint, mem_total bigint,
		     net_rx_bps bigint, net_tx_bps bigint, uptime_s bigint)
		ON CONFLICT (asset_id, ts) DO NOTHING`, ts, payload)
	return err
}

func knownGuests(ctx context.Context, tx pgx.Tx, parentID string, refs []string) ([]knownGuest, error) {
	rows, err := tx.Query(ctx, `
		SELECT a.id, a.external_ref, a.kind, a.discovered_state,
		       EXISTS (SELECT 1 FROM agents ag WHERE ag.asset_id = a.id AND `+db.AgentOnlineSQL("ag")+`)
		FROM assets a
		WHERE a.parent_id = $1 AND a.external_ref = ANY($2::text[])
		ORDER BY a.external_ref`, parentID, refs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []knownGuest
	for rows.Next() {
		var k knownGuest
		if err := rows.Scan(&k.ID, &k.Ref, &k.Kind, &k.State, &k.OwnAgent); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// updateStates writes changed discovered states. Rows are locked in
// reference order first (like inventories do) to avoid lock-order deadlocks
// with a concurrent inventory of the same node.
func updateStates(ctx context.Context, tx pgx.Tx, changes []stateChange) ([]string, error) {
	ids := make([]string, len(changes))
	for i, c := range changes {
		ids[i] = c.ID
	}
	if _, err := tx.Exec(ctx, `
		SELECT 1 FROM assets WHERE id = ANY($1::uuid[]) ORDER BY external_ref FOR NO KEY UPDATE`, ids); err != nil {
		return nil, err
	}
	payload, err := jsonParam(changes)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		UPDATE assets AS a SET discovered_state = x.state, updated_at = now()
		FROM jsonb_to_recordset($1::jsonb) AS x(id uuid, state text)
		WHERE a.id = x.id AND a.discovered_state IS DISTINCT FROM x.state
		RETURNING a.id`, payload)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0, len(changes))
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
