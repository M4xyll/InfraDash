package ddos

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/events"
)

// Store turns provider observations into ddos_events / ddos_protected_ips
// rows and publishes the ddos.event_* bus events. It is shared by every
// provider (OVH, generic HTTP polling, inbound webhook).
type Store struct {
	db  *pgxpool.Pool
	bus *events.Bus
	log *slog.Logger
	now func() time.Time
}

// Result counts what Apply did.
type Result struct {
	Accepted  int // observations stored
	Rejected  int // invalid observations skipped
	Started   int
	Updated   int
	Ended     int
	Protected int
}

// pendingEvent is a bus event to publish once the transaction committed.
type pendingEvent struct {
	id     string
	change change
}

// Apply stores a batch for one integration in a single transaction, then
// publishes the resulting events. Invalid observations are skipped and
// counted (callers needing strict validation validate beforehand).
func (s *Store) Apply(ctx context.Context, integrationID string, b Batch) (Result, error) {
	var (
		res     Result
		pending []pendingEvent
	)
	now := s.now().UTC().Truncate(time.Microsecond) // PostgreSQL precision
	err := db.WithTx(ctx, s.db, func(tx pgx.Tx) error {
		res, pending = Result{}, nil
		if err := lockIntegration(ctx, tx, integrationID); err != nil {
			return err
		}
		seen := make([]string, 0, len(b.Events))
		for _, raw := range b.Events {
			o, err := normalizeObservation(raw, now)
			if err != nil {
				res.Rejected++
				if id := raw.ExternalID; id != "" {
					// Never end an attack because one report of it was malformed.
					seen = append(seen, id)
				}
				continue
			}
			seen = append(seen, o.ExternalID)
			id, ch, err := applyObservation(ctx, tx, integrationID, o, b.EndedIsFinal, now)
			if err != nil {
				return fmt.Errorf("store ddos event: %w", err)
			}
			res.Accepted++
			pending = appendPending(pending, id, ch)
		}
		if b.EndMissing {
			ended, err := endMissingEvents(ctx, tx, integrationID, seen, now)
			if err != nil {
				return fmt.Errorf("end missing ddos events: %w", err)
			}
			for _, id := range ended {
				pending = appendPending(pending, id, changeEnded)
			}
		}
		n, err := applyProtected(ctx, tx, integrationID, b)
		if err != nil {
			return err
		}
		res.Protected = n
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	for _, p := range pending {
		switch p.change {
		case changeStarted:
			res.Started++
		case changeUpdated:
			res.Updated++
		case changeEnded:
			res.Ended++
		}
	}
	s.publish(ctx, pending)
	return res, nil
}

// applyObservation inserts or merges one normalised observation.
func applyObservation(ctx context.Context, tx pgx.Tx, integrationID string, o Observation, endedIsFinal bool, now time.Time) (string, change, error) {
	id, cur, ok, err := selectEventForUpdate(ctx, tx, integrationID, o.ExternalID)
	if err != nil {
		return "", changeNone, err
	}
	if !ok {
		st, ch := newEventState(o, now)
		id, err := insertEvent(ctx, tx, integrationID, o.ExternalID, o.IP, st)
		return id, ch, err
	}
	if endedIsFinal && cur.Status == StatusEnded && o.Active {
		// Late report of an attack already over: keep its figures only.
		o.Active, o.EndedAt = false, time.Time{}
	}
	next, ch, dirty := mergeEvent(cur, o, now)
	// Active rows are always touched so their asset follows IPAM changes.
	if dirty || next.Status == StatusActive {
		if err := updateEvent(ctx, tx, id, next, dirty); err != nil {
			return "", changeNone, err
		}
	}
	return id, ch, nil
}

// applyProtected upserts the batch's protected IPs (merging duplicates),
// optionally drops the ones no longer reported, and refreshes under_attack.
func applyProtected(ctx context.Context, tx pgx.Tx, integrationID string, b Batch) (int, error) {
	merged := mergeProtected(b.Protected)
	keep := make([]string, 0, len(merged))
	var reported []string
	for _, p := range merged {
		if err := upsertProtected(ctx, tx, integrationID, p); err != nil {
			return 0, fmt.Errorf("store protected ip: %w", err)
		}
		keep = append(keep, p.IP)
		if p.UnderAttack {
			reported = append(reported, p.IP)
		}
	}
	if b.ReplaceProtected {
		if err := deleteMissingProtected(ctx, tx, integrationID, keep); err != nil {
			return 0, fmt.Errorf("remove stale protected ips: %w", err)
		}
	}
	if err := refreshUnderAttack(ctx, tx, integrationID, reported); err != nil {
		return 0, fmt.Errorf("refresh under_attack: %w", err)
	}
	return len(merged), nil
}

// mergeProtected normalises and de-duplicates protected IPs: a permanent
// mitigation wins over any other mode, under_attack is OR-ed. Invalid entries
// are dropped. Order of first appearance is kept.
func mergeProtected(in []ProtectedObservation) []ProtectedObservation {
	out := make([]ProtectedObservation, 0, len(in))
	index := map[string]int{}
	for _, raw := range in {
		p, err := normalizeProtected(raw)
		if err != nil {
			continue
		}
		i, dup := index[p.IP]
		if !dup {
			index[p.IP] = len(out)
			out = append(out, p)
			continue
		}
		if mitigationRank(p.Mitigation) > mitigationRank(out[i].Mitigation) {
			out[i].Mitigation = p.Mitigation
		}
		out[i].UnderAttack = out[i].UnderAttack || p.UnderAttack
	}
	return out
}

func mitigationRank(m string) int {
	switch m {
	case MitigationPermanent:
		return 3
	case MitigationAuto:
		return 2
	case MitigationOff:
		return 1
	default:
		return 0
	}
}

// appendPending records a bus event, collapsing duplicates for the same
// attack (one batch may report it several times): a start already covers a
// later update, and identical changes are published once.
func appendPending(list []pendingEvent, id string, ch change) []pendingEvent {
	if ch == changeNone {
		return list
	}
	for _, p := range list {
		if p.id != id {
			continue
		}
		if p.change == ch || (ch == changeUpdated && p.change == changeStarted) {
			return list
		}
	}
	return append(list, pendingEvent{id: id, change: ch})
}

// publish loads the API shape of the changed events and publishes them. The
// data is committed already, so failures are only logged.
func (s *Store) publish(ctx context.Context, pending []pendingEvent) {
	if len(pending) == 0 || s.bus == nil {
		return
	}
	ids := make([]string, 0, len(pending))
	for _, p := range pending {
		ids = append(ids, p.id)
	}
	byID, err := getEventsByIDs(context.WithoutCancel(ctx), s.db, ids, s.now())
	if err != nil {
		s.log.Error("ddos: load events to publish", "err", err)
		return
	}
	for _, p := range pending {
		ev, ok := byID[p.id]
		if !ok {
			continue // deleted meanwhile (integration removed)
		}
		switch p.change {
		case changeStarted:
			s.bus.Publish(events.DDoSEventStarted, ev)
		case changeUpdated:
			s.bus.Publish(events.DDoSEventUpdated, ev)
		case changeEnded:
			s.bus.Publish(events.DDoSEventEnded, ev)
		}
	}
}
