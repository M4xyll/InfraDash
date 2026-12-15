package ddos

import (
	"context"
	"time"
)

// timelineDays is the length of the summary timeline (today included).
const timelineDays = 30

// timelineStart is midnight UTC of the first timeline day.
func timelineStart(now time.Time) time.Time {
	y, m, d := now.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -(timelineDays - 1))
}

// buildTimeline returns one row per UTC day, oldest first, ending today;
// days without attacks are zero-filled.
func buildTimeline(now time.Time, rows map[string]dayAggregate) []TimelineDay {
	start := timelineStart(now)
	out := make([]TimelineDay, 0, timelineDays)
	for i := 0; i < timelineDays; i++ {
		day := start.AddDate(0, 0, i).Format(time.DateOnly)
		agg := rows[day]
		out = append(out, TimelineDay{Day: day, Attacks: agg.Attacks, PeakBps: agg.PeakBps})
	}
	return out
}

// summary assembles GET /ddos/summary.
func (m *Module) summary(ctx context.Context) (Summary, error) {
	now := m.now().UTC()
	c, err := loadSummaryCounters(ctx, m.db, now)
	if err != nil {
		return Summary{}, err
	}
	last, err := lastEvent(ctx, m.db, now)
	if err != nil {
		return Summary{}, err
	}
	providers, err := loadProviders(ctx, m.db, ProviderTypes())
	if err != nil {
		return Summary{}, err
	}
	days, err := loadTimeline(ctx, m.db, timelineStart(now))
	if err != nil {
		return Summary{}, err
	}
	return Summary{
		ActiveAttacks:  c.Active,
		Attacks24h:     c.Last24h,
		Attacks30d:     c.Last30d,
		ProtectedIPs:   c.ProtectedIPs,
		IPsUnderAttack: c.IPsUnderAttack,
		MaxPeakBps30d:  c.MaxPeakBps30d,
		LastAttack:     last,
		Providers:      providers,
		Timeline:       buildTimeline(now, days),
	}, nil
}
