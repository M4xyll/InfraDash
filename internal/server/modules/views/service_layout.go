package views

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/audit"
	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/internal/server/identity"
)

// Default-layout invariant: once at least one layout exists, exactly one is
// the default. Marking a layout as default unsets the others in the same
// transaction; un-marking or deleting the default promotes the most recently
// updated other layout; the first layout becomes the default.

func errLayoutNotFound() *httpx.Error { return httpx.NotFound("Topology layout") }

func errLayoutNameTaken() *httpx.Error {
	return httpx.Conflict("A topology layout with this name already exists")
}

func (m *Module) auditLayout(ctx context.Context, action, id string, meta map[string]any) {
	m.audit.Log(ctx, audit.Entry{Action: action, TargetType: "topology_layout", TargetID: id, Metadata: meta})
}

func layoutAuditMeta(in layoutInput) map[string]any {
	return map[string]any{"name": in.Name, "is_default": in.IsDefault, "positions": in.PositionCount}
}

// createLayout stores a new layout.
func (m *Module) createLayout(ctx context.Context, caller *identity.Principal, req *layoutRequest) (TopologyLayout, error) {
	in, err := req.validate()
	if err != nil {
		return TopologyLayout{}, err
	}
	var createdBy *string
	if caller != nil && caller.UserID != "" {
		createdBy = ptr(caller.UserID)
	}
	var id string
	err = db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		if err := lockLayouts(ctx, tx); err != nil {
			return err
		}
		if in.IsDefault {
			if err := clearDefault(ctx, tx, ""); err != nil {
				return err
			}
		}
		if id, err = insertLayout(ctx, tx, in, createdBy); err != nil {
			return err
		}
		return ensureDefault(ctx, tx, "")
	})
	if err != nil {
		return TopologyLayout{}, mapLayoutError(err)
	}
	layout, err := getLayout(ctx, m.pool, id)
	if err != nil {
		return TopologyLayout{}, mapLayoutError(err)
	}
	in.IsDefault = layout.IsDefault
	m.auditLayout(ctx, "topology.layout.create", id, layoutAuditMeta(in))
	return layout, nil
}

// replaceLayout overwrites every field of a layout (PUT semantics).
func (m *Module) replaceLayout(ctx context.Context, id string, req *layoutRequest) (TopologyLayout, error) {
	in, err := req.validate()
	if err != nil {
		return TopologyLayout{}, err
	}
	err = db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		if err := lockLayouts(ctx, tx); err != nil {
			return err
		}
		exists, err := layoutExists(ctx, tx, id)
		if err != nil {
			return err
		}
		if !exists {
			return errLayoutNotFound()
		}
		if in.IsDefault {
			if err := clearDefault(ctx, tx, id); err != nil {
				return err
			}
		}
		if err := replaceLayout(ctx, tx, id, in); err != nil {
			return err
		}
		return ensureDefault(ctx, tx, id)
	})
	if err != nil {
		return TopologyLayout{}, mapLayoutError(err)
	}
	layout, err := getLayout(ctx, m.pool, id)
	if err != nil {
		return TopologyLayout{}, mapLayoutError(err)
	}
	in.IsDefault = layout.IsDefault
	m.auditLayout(ctx, "topology.layout.update", id, layoutAuditMeta(in))
	return layout, nil
}

// deleteLayout removes a layout, promoting another one when it was the default.
func (m *Module) deleteLayout(ctx context.Context, id string) error {
	var name string
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		if err := lockLayouts(ctx, tx); err != nil {
			return err
		}
		var err error
		if name, err = deleteLayout(ctx, tx, id); err != nil {
			return err
		}
		return ensureDefault(ctx, tx, "")
	})
	if err != nil {
		return mapLayoutError(err)
	}
	m.auditLayout(ctx, "topology.layout.delete", id, map[string]any{"name": name})
	return nil
}

// layout returns one layout.
func (m *Module) layout(ctx context.Context, id string) (TopologyLayout, error) {
	l, err := getLayout(ctx, m.pool, id)
	if err != nil {
		return TopologyLayout{}, mapLayoutError(err)
	}
	return l, nil
}

func mapLayoutError(err error) error {
	switch {
	case err == nil:
		return nil
	case db.IsNoRows(err):
		return errLayoutNotFound()
	case db.IsUniqueViolation(err) && db.ConstraintName(err) == "topology_layouts_name_key":
		return errLayoutNameTaken()
	}
	return err
}
