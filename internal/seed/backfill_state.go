package seed

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// backdate gives the seeded rows the creation dates their history implies
// (a server racked two years ago, a monitor older than its results). Only
// rows created by the seeding (created_at after the anchor) are touched.
func (b *Backfill) backdate(ctx context.Context) (int64, error) {
	var assets, agents idTimes
	for _, s := range b.P.Servers {
		assets.add(b.id(s.Key), b.Anchor.Add(-s.Age))
	}
	for _, v := range b.P.VMs {
		assets.add(b.id(v.Key), b.Anchor.Add(-v.Age))
	}
	for _, c := range b.P.Containers {
		assets.add(b.id(c.Key), b.Anchor.Add(-c.Age))
	}
	for _, s := range b.P.MetricSeries(b.Anchor) {
		agents.add(b.id(s.Key), s.From)
	}
	var locations, monitors idTimes
	for _, l := range b.P.Locations {
		locations.add(b.id("loc:"+l.Key), b.Anchor.Add(-l.Age))
	}
	for _, m := range b.P.Monitors {
		monitors.add(b.id(m.Key), b.Anchor.Add(-MonitorHistory-time.Hour))
	}
	var total int64
	err := pgx.BeginFunc(ctx, b.DB, func(tx pgx.Tx) error {
		for _, q := range []struct {
			sql string
			set idTimes
		}{
			{`UPDATE assets t SET created_at = x.at FROM unnest($1::uuid[], $2::timestamptz[]) AS x(id, at)
			  WHERE t.id = x.id AND t.created_at >= $3`, assets},
			{`UPDATE locations t SET created_at = x.at FROM unnest($1::uuid[], $2::timestamptz[]) AS x(id, at)
			  WHERE t.id = x.id AND t.created_at >= $3`, locations},
			{`UPDATE monitors t SET created_at = x.at FROM unnest($1::uuid[], $2::timestamptz[]) AS x(id, at)
			  WHERE t.id = x.id AND t.created_at >= $3`, monitors},
			{`UPDATE agents t SET created_at = x.at FROM unnest($1::uuid[], $2::timestamptz[]) AS x(id, at)
			  WHERE t.asset_id = x.id AND t.status = 'active' AND t.created_at >= $3`, agents},
		} {
			tag, err := tx.Exec(ctx, q.sql, q.set.ids, q.set.times, b.Anchor)
			if err != nil {
				return err
			}
			total += tag.RowsAffected()
		}
		return nil
	})
	return total, err
}

// statusEvents replaces the seeded subjects' events: the history before the
// anchor, plus (see Settled) the transitions the seeding itself caused —
// every asset and monitor starts unknown, which a month-old fleet would not
// show.
func (b *Backfill) statusEvents(ctx context.Context) (int64, error) {
	var assetIDs, monitorIDs []string
	for _, k := range b.P.assetKeys() {
		if id := b.id(k); id != "" {
			assetIDs = append(assetIDs, id)
		}
	}
	for _, c := range b.P.Containers {
		if id := b.id(c.Key); id != "" {
			assetIDs = append(assetIDs, id)
		}
	}
	for _, m := range b.P.Monitors {
		if id := b.id(m.Key); id != "" {
			monitorIDs = append(monitorIDs, id)
		}
	}
	var rows [][]any
	for _, e := range b.P.StatusHistory(b.Anchor) {
		asset, monitor := b.id(e.Asset), b.id(e.Monitor)
		if asset == "" && monitor == "" {
			continue
		}
		rows = append(rows, []any{nullable(asset != "", asset), nullable(monitor != "", monitor), e.From, e.To, e.Reason, e.At})
	}
	// Before the anchor everything is replaced; right after a seeding, so are
	// the seeding's own transitions (and the "unknown → …" ones the engine
	// may still be recording for assets that appeared last).
	cutoff, artefacts := b.Anchor, false
	if !b.Settled.IsZero() {
		cutoff, artefacts = later(b.Anchor, b.Settled), true
	}
	var n int64
	err := pgx.BeginFunc(ctx, b.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			DELETE FROM status_events
			 WHERE (asset_id = ANY($1::uuid[]) OR monitor_id = ANY($2::uuid[]))
			   AND (occurred_at < $3 OR ($4 AND from_status = 'unknown'))`,
			assetIDs, monitorIDs, cutoff, artefacts); err != nil {
			return err
		}
		var err error
		n, err = tx.CopyFrom(ctx, pgx.Identifier{"status_events"},
			[]string{"asset_id", "monitor_id", "from_status", "to_status", "reason", "occurred_at"}, pgx.CopyFromRows(rows))
		return err
	})
	return n, err
}

// currentState aligns the live rows with the end of the history: monitors
// get their final state (unless a real check already moved them), silent
// agents their last contact, assets (right after a seeding) their final
// status, and statuses the time they last changed.
func (b *Backfill) currentState(ctx context.Context) (int64, error) {
	var total int64
	err := pgx.BeginFunc(ctx, b.DB, func(tx pgx.Tx) error {
		for i := range b.P.Monitors {
			m := &b.P.Monitors[i]
			id := b.id(m.Key)
			if id == "" {
				continue
			}
			_, st := m.Replay(b.Anchor)
			// SET expressions read the old row: a monitor already checked
			// keeps its real result and only gets the history's change time.
			tag, err := tx.Exec(ctx, `
				UPDATE monitors SET
				       status = CASE WHEN status = 'unknown' THEN $2 ELSE status END,
				       consecutive_failures = CASE WHEN status = 'unknown' THEN $3 ELSE consecutive_failures END,
				       last_checked_at = COALESCE(last_checked_at, $4),
				       last_latency_ms = CASE WHEN last_checked_at IS NULL THEN $5 ELSE last_latency_ms END,
				       last_error = CASE WHEN last_checked_at IS NULL THEN $6 ELSE last_error END,
				       status_changed_at = CASE WHEN status IN ('unknown', $2) THEN $7 ELSE status_changed_at END
				 WHERE id = $1 AND enabled
				   AND NOT EXISTS (SELECT 1 FROM status_events e WHERE e.monitor_id = $1 AND e.occurred_at >= $8)`,
				id, st.Status, st.Failures, st.Last.TS, nullable(st.Last.OK, float32(st.Last.Latency)), st.Last.Error,
				st.ChangedAt, b.Anchor)
			if err != nil {
				return err
			}
			total += tag.RowsAffected()
		}
		n, err := b.silentAgents(ctx, tx)
		total += n
		if err != nil {
			return err
		}
		if !b.Settled.IsZero() {
			if n, err = b.finalStatuses(ctx, tx); err != nil {
				return err
			}
			total += n
		}
		_, err = b.statusChangedAt(ctx, tx)
		return err
	})
	return total, err
}

// silentAgents backdates the last contact of agents that stopped reporting.
func (b *Backfill) silentAgents(ctx context.Context, tx pgx.Tx) (int64, error) {
	var total int64
	for _, h := range b.P.AgentHosts() {
		id := b.id(h.Host.Key)
		if id == "" || h.Host.Agent.OfflineFor <= 0 {
			continue
		}
		last := b.Anchor.Add(-h.Host.Agent.OfflineFor)
		tag, err := tx.Exec(ctx, `
			UPDATE agents SET last_seen_at = $2, last_inventory_at = LEAST(COALESCE(last_inventory_at, $2), $2)
			 WHERE asset_id = $1 AND status = 'active'`, id, last)
		if err != nil {
			return total, err
		}
		total += tag.RowsAffected()
	}
	return total, nil
}

// finalStatuses gives the assets the history covers the status it ends
// with, as the status engine would compute it from the monitor states and
// agent contacts written above. Doing it here, in the same transaction,
// leaves the engine nothing to change: otherwise it would record, at
// seeding time, transitions the history already holds. The transitions the
// seeding caused for these assets are dropped for the same reason.
func (b *Backfill) finalStatuses(ctx context.Context, tx pgx.Tx) (int64, error) {
	ages := map[string]time.Duration{}
	for _, s := range b.P.Servers {
		ages[s.Key] = s.Age
	}
	for _, v := range b.P.VMs {
		ages[v.Key] = v.Age
	}
	var total int64
	for key, f := range b.P.FinalStatuses(b.Anchor) {
		id := b.id(key)
		if id == "" {
			continue
		}
		at := f.ChangedAt
		if at.IsZero() {
			at = b.Anchor.Add(-ages[key])
		}
		tag, err := tx.Exec(ctx, `
			UPDATE assets SET status = $2, status_reason = $3, status_changed_at = $4
			 WHERE id = $1 AND status <> 'maintenance'`, id, f.Status, f.Reason, at)
		if err != nil {
			return total, err
		}
		total += tag.RowsAffected()
		if _, err := tx.Exec(ctx, `DELETE FROM status_events WHERE asset_id = $1 AND occurred_at >= $2`, id, b.Anchor); err != nil {
			return total, err
		}
	}
	return total, nil
}

// statusChangedAt dates the current status of the seeded assets: their last
// historical transition, else their creation, unless a real transition
// happened since the seeding.
func (b *Backfill) statusChangedAt(ctx context.Context, tx pgx.Tx) (int64, error) {
	last := map[string]time.Time{}
	for _, e := range b.P.StatusHistory(b.Anchor) {
		if e.Asset != "" {
			last[e.Asset] = e.At
		}
	}
	var set idTimes
	add := func(key string, age time.Duration) {
		at, ok := last[key]
		if !ok {
			at = b.Anchor.Add(-age)
		}
		set.add(b.id(key), at)
	}
	for _, s := range b.P.Servers {
		if s.Agent.OfflineFor == 0 {
			add(s.Key, s.Age)
		}
	}
	for _, v := range b.P.VMs {
		add(v.Key, v.Age)
	}
	for _, c := range b.P.Containers {
		add(c.Key, c.Age)
	}
	tag, err := tx.Exec(ctx, `
		UPDATE assets a SET status_changed_at = x.at FROM unnest($1::uuid[], $2::timestamptz[]) AS x(id, at)
		 WHERE a.id = x.id AND a.status <> 'unknown' AND (a.status_changed_at IS NULL OR a.status_changed_at >= $3)
		   AND NOT EXISTS (SELECT 1 FROM status_events e WHERE e.asset_id = a.id AND e.occurred_at >= $3)`,
		set.ids, set.times, b.Anchor)
	return tag.RowsAffected(), err
}

// idTimes is a pair of parallel arrays for unnest().
type idTimes struct {
	ids   []string
	times []time.Time
}

func (s *idTimes) add(id string, t time.Time) {
	if id != "" {
		s.ids, s.times = append(s.ids, id), append(s.times, t.UTC())
	}
}
