package auditlog

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/infradash/infradash/internal/server/httpx"
)

// repository reads and purges audit_logs (writes go through audit.Logger).
type repository struct {
	db *pgxpool.Pool
}

// list returns one page of entries matching f, newest first, and the total.
func (r *repository) list(ctx context.Context, f Filter, page httpx.Page) ([]Entry, int, error) {
	where, args := f.where()
	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM audit_logs`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, page.Limit, page.Offset)
	query := fmt.Sprintf(`
		SELECT id, occurred_at, actor_type, actor_id, actor_label, action, target_type, target_id,
		       host(ip), success, metadata
		  FROM audit_logs%s
		 ORDER BY occurred_at DESC, id DESC
		 LIMIT $%d OFFSET $%d`, where, len(args)-1, len(args))
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.ID, &e.OccurredAt, &e.ActorType, &e.ActorID, &e.ActorLabel, &e.Action,
			&e.TargetType, &e.TargetID, &e.IP, &e.Success, &e.Metadata); err != nil {
			return nil, 0, err
		}
		e.OccurredAt = e.OccurredAt.UTC()
		if len(e.Metadata) == 0 {
			e.Metadata = []byte(`{}`)
		}
		out = append(out, e)
	}
	return out, total, rows.Err()
}

// purgeBatch deletes up to limit entries older than cutoff and returns how
// many were deleted. Small batches keep each transaction and its locks short.
func (r *repository) purgeBatch(ctx context.Context, cutoff time.Time, limit int) (int64, error) {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM audit_logs
		 WHERE id IN (SELECT id FROM audit_logs WHERE occurred_at < $1 LIMIT $2)`, cutoff, limit)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
