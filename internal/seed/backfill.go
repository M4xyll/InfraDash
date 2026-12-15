package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Backfill writes the history the API cannot create (it only accepts data
// "now"): metric rollups and raw samples, monitor results, status events,
// the last contact of agents that went silent, and creation dates. It goes
// straight to the database, with positional parameters only, and is
// idempotent: rows that exist are kept (ON CONFLICT DO NOTHING) and the
// seeded subjects' events before the anchor are replaced.
type Backfill struct {
	DB     *pgx.Conn
	P      *Plan
	Anchor time.Time         // end of the history (the seeding time)
	IDs    map[string]string // plan key → id on the server
	// Settled is the end of the seeding run when the backfill directly
	// follows it: status transitions recorded in [Anchor, Settled) are
	// artefacts of the seeding (assets appear "unknown", maintenance is set
	// after discovery...) and are replaced by the history. Zero when
	// backfilling an instance seeded earlier: later transitions are real
	// and kept, and current states are left to the server.
	Settled time.Time
	Log     func(format string, args ...any)
}

// ConnectDB opens the backfill connection.
func ConnectDB(ctx context.Context, url string) (*pgx.Conn, error) {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		// The parse error can echo the URL, password included.
		return nil, fmt.Errorf("invalid database URL")
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("database connection failed: %w", err)
	}
	return conn, nil
}

// Run writes every part of the history.
func (b *Backfill) Run(ctx context.Context) error {
	if b.Log == nil {
		b.Log = func(string, ...any) {}
	}
	steps := []struct {
		name string
		fn   func(context.Context) (int64, error)
	}{
		{"creation dates", b.backdate},
		{"metric rollups (30 days)", b.rollups},
		{"raw metric samples (6 hours)", b.samples},
		{"monitor results (7 days)", b.monitorResults},
		{"status events", b.statusEvents},
		{"monitor and agent state", b.currentState},
	}
	for _, st := range steps {
		start := time.Now()
		n, err := st.fn(ctx)
		if err != nil {
			return fmt.Errorf("backfill %s: %w", st.name, err)
		}
		b.Log("✔ history: %s, %d rows (%s)", st.name, n, time.Since(start).Round(time.Millisecond))
	}
	return nil
}

// id returns the id of a plan key, "" when the entity is not on the server.
func (b *Backfill) id(key string) string { return b.IDs[key] }

// copyThenInsert bulk-loads rows into a temporary copy of table and moves
// them into it, skipping rows that already exist.
func (b *Backfill) copyThenInsert(ctx context.Context, table string, cols []string, conflict string, src pgx.CopyFromSource) (int64, error) {
	var moved int64
	err := pgx.BeginFunc(ctx, b.DB, func(tx pgx.Tx) error {
		tmp := "seed_" + table
		// Identifiers come from this file, never from input.
		if _, err := tx.Exec(ctx, "CREATE TEMP TABLE "+tmp+" (LIKE "+table+" INCLUDING DEFAULTS) ON COMMIT DROP"); err != nil {
			return err
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{tmp}, cols, src); err != nil {
			return err
		}
		list := joinCols(cols)
		tag, err := tx.Exec(ctx, "INSERT INTO "+table+" ("+list+") SELECT "+list+" FROM "+tmp+" ON CONFLICT "+conflict+" DO NOTHING")
		moved = tag.RowsAffected()
		return err
	})
	return moved, err
}

func joinCols(cols []string) string {
	out := ""
	for i, c := range cols {
		if i > 0 {
			out += ", "
		}
		out += c
	}
	return out
}

// rowSource adapts a pull function to pgx.CopyFromSource.
type rowSource struct {
	next func() ([]any, bool)
	row  []any
}

func (r *rowSource) Next() bool {
	var ok bool
	r.row, ok = r.next()
	return ok
}
func (r *rowSource) Values() ([]any, error) { return r.row, nil }
func (r *rowSource) Err() error             { return nil }

// nullable returns nil (SQL NULL) for host-only columns of guest samples.
func nullable[T any](set bool, v T) any {
	if !set {
		return nil
	}
	return v
}
