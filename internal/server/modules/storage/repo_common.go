package storage

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/infradash/infradash/internal/server/apitypes"
	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
)

// where accumulates AND-ed conditions with positional parameters. Formats
// are constants of this package; only values travel as parameters.
type where struct {
	conds []string
	args  []any
}

// add appends a condition; every %[1]d in format is the new parameter index.
func (w *where) add(format string, arg any) {
	w.args = append(w.args, arg)
	w.conds = append(w.conds, fmt.Sprintf(format, len(w.args)))
}

func (w *where) sql() string {
	if len(w.conds) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(w.conds, " AND ")
}

// page appends LIMIT/OFFSET parameters and returns their SQL.
func (w *where) page(p httpx.Page) (string, []any) {
	args := append(append([]any{}, w.args...), p.Limit, p.Offset)
	return fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)-1, len(args)), args
}

// likePattern escapes LIKE metacharacters and wraps q in wildcards.
func likePattern(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(q) + "%"
}

// assetRefCols receives the nullable a.id, a.kind, a.name, a.status columns
// of a LEFT JOIN on assets.
type assetRefCols struct {
	id, kind, name, status *string
}

func (c *assetRefCols) dest() []any { return []any{&c.id, &c.kind, &c.name, &c.status} }

func (c *assetRefCols) ref() *apitypes.AssetRef {
	if c.id == nil {
		return nil
	}
	return &apitypes.AssetRef{ID: *c.id, Kind: deref(c.kind), Name: deref(c.name), Status: deref(c.status)}
}

// namedRefCols receives the nullable id, name columns of a LEFT JOIN.
type namedRefCols struct {
	id, name *string
}

func (c *namedRefCols) dest() []any { return []any{&c.id, &c.name} }

func (c *namedRefCols) ref() *apitypes.NamedRef {
	if c.id == nil {
		return nil
	}
	return &apitypes.NamedRef{ID: *c.id, Name: deref(c.name)}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// Reference kinds checked before writes, so a dangling id is a clear 422 on
// the offending field rather than a generic foreign-key error.
const (
	refAsset    = `SELECT EXISTS (SELECT 1 FROM assets WHERE id = $1)`
	refLocation = `SELECT EXISTS (SELECT 1 FROM locations WHERE id = $1)`
	refPool     = `SELECT EXISTS (SELECT 1 FROM storage_pools WHERE id = $1)`
	refTarget   = `SELECT EXISTS (SELECT 1 FROM backup_targets WHERE id = $1)`
)

// refCheck is one reference to verify; a nil ID is skipped.
type refCheck struct {
	field string
	query string
	id    *string
}

// checkRefs verifies that every referenced row exists.
func checkRefs(ctx context.Context, q db.Querier, checks ...refCheck) error {
	v := httpx.NewValidator()
	for _, c := range checks {
		if c.id == nil {
			continue
		}
		var ok bool
		if err := q.QueryRow(ctx, c.query, *c.id).Scan(&ok); err != nil {
			return err
		}
		v.Check(ok, c.field, "does not exist")
	}
	return v.Err()
}

// mapWriteError turns constraint violations that validation could not catch
// (concurrent deletes, unique names) into explicit client errors.
func mapWriteError(err error) error {
	switch {
	case err == nil:
		return nil
	case db.IsUniqueViolation(err) && db.ConstraintName(err) == "backup_targets_name_key":
		return httpx.Conflict("A backup target with this name already exists").WithCause(err)
	case db.IsForeignKeyViolation(err):
		return httpx.Validation(map[string]string{
			"reference": "a referenced resource no longer exists",
		}).WithCause(err)
	}
	return err
}
