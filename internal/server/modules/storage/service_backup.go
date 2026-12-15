package storage

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/infradash/infradash/internal/server/db"
	"github.com/infradash/infradash/internal/server/events"
)

// createTarget creates a backup target.
func (m *Module) createTarget(ctx context.Context, in *createTargetRequest) (Target, error) {
	f := in.fields()
	if err := validateTarget(&f, in.capacityProvided()); err != nil {
		return Target{}, err
	}
	resolveTargetCapacity(nil, &f, in.capacityProvided(), m.now())
	var id string
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		if err := checkRefs(ctx, tx,
			refCheck{"asset_id", refAsset, f.AssetID},
			refCheck{"location_id", refLocation, f.LocationID}); err != nil {
			return err
		}
		var err error
		id, err = insertTarget(ctx, tx, &f)
		return err
	})
	if err != nil {
		return Target{}, mapWriteError(err)
	}
	m.auditLog(ctx, "backup.target.create", auditTarget, id, map[string]any{
		"name": f.Name, "type": f.Type, "capacity_source": f.CapacitySource,
	})
	return getTarget(ctx, m.pool, id)
}

// updateTarget edits a backup target.
func (m *Module) updateTarget(ctx context.Context, id string, in *updateTargetRequest) (Target, error) {
	var name string
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		cur, err := lockTarget(ctx, tx, id)
		if err != nil {
			return err
		}
		f := in.apply(cur)
		if err := validateTarget(&f, in.capacityProvided()); err != nil {
			return err
		}
		resolveTargetCapacity(&cur, &f, in.capacityProvided(), m.now())
		name = f.Name
		if err := checkRefs(ctx, tx,
			refCheck{"asset_id", refAsset, changedRef(in.AssetID, f.AssetID)},
			refCheck{"location_id", refLocation, changedRef(in.LocationID, f.LocationID)}); err != nil {
			return err
		}
		return updateTarget(ctx, tx, id, &f)
	})
	if err != nil {
		return Target{}, mapWriteError(err)
	}
	m.auditLog(ctx, "backup.target.update", auditTarget, id, map[string]any{
		"name": name, "fields": in.changedFields(),
	})
	return getTarget(ctx, m.pool, id)
}

// deleteTarget deletes a backup target and its jobs.
func (m *Module) deleteTarget(ctx context.Context, id string) error {
	name, err := deleteTarget(ctx, m.pool, id)
	if err != nil {
		return err
	}
	m.auditLog(ctx, "backup.target.delete", auditTarget, id, map[string]any{"name": name})
	return nil
}

// createJob creates a backup job.
func (m *Module) createJob(ctx context.Context, in *createJobRequest) (Job, error) {
	f := in.fields()
	if err := validateJob(&f); err != nil {
		return Job{}, err
	}
	var id string
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		if err := checkRefs(ctx, tx,
			refCheck{"target_id", refTarget, &f.TargetID},
			refCheck{"asset_id", refAsset, f.AssetID}); err != nil {
			return err
		}
		var err error
		id, err = insertJob(ctx, tx, &f)
		return err
	})
	if err != nil {
		return Job{}, mapWriteError(err)
	}
	m.auditLog(ctx, "backup.job.create", auditJob, id, map[string]any{"name": f.Name, "target_id": f.TargetID})
	return getJob(ctx, m.pool, id)
}

// updateJob edits a backup job.
func (m *Module) updateJob(ctx context.Context, id string, in *updateJobRequest) (Job, error) {
	var name string
	err := db.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
		cur, err := lockJob(ctx, tx, id)
		if err != nil {
			return err
		}
		f := in.apply(cur)
		if err := validateJob(&f); err != nil {
			return err
		}
		name = f.Name
		var targetRef *string
		if in.TargetID != nil {
			targetRef = &f.TargetID
		}
		if err := checkRefs(ctx, tx,
			refCheck{"target_id", refTarget, targetRef},
			refCheck{"asset_id", refAsset, changedRef(in.AssetID, f.AssetID)}); err != nil {
			return err
		}
		return updateJob(ctx, tx, id, &f)
	})
	if err != nil {
		return Job{}, mapWriteError(err)
	}
	m.auditLog(ctx, "backup.job.update", auditJob, id, map[string]any{"name": name, "fields": in.changedFields()})
	return getJob(ctx, m.pool, id)
}

// deleteJob deletes a backup job.
func (m *Module) deleteJob(ctx context.Context, id string) error {
	name, err := deleteJob(ctx, m.pool, id)
	if err != nil {
		return err
	}
	m.auditLog(ctx, "backup.job.delete", auditJob, id, map[string]any{"name": name})
	return nil
}

// reportJob records the outcome of a run reported by a backup script and
// notifies on failure.
func (m *Module) reportJob(ctx context.Context, id string, in *reportJobRequest) (Job, error) {
	r, err := validateReport(in, m.now())
	if err != nil {
		return Job{}, err
	}
	if err := recordJobReport(ctx, m.pool, id, &r); err != nil {
		return Job{}, err
	}
	meta := map[string]any{"status": r.Status, "finished_at": r.FinishedAt}
	if r.SizeBytes != nil {
		meta["size_bytes"] = *r.SizeBytes
	}
	m.auditLog(ctx, "backup.job.report", auditJob, id, meta)

	job, err := getJob(ctx, m.pool, id)
	if err != nil {
		return Job{}, err
	}
	if r.Status == statusFailed {
		assetName := ""
		if job.Asset != nil {
			assetName = job.Asset.Name
		}
		m.bus.Publish(events.BackupFailed, events.BackupFailedData{
			JobID: job.ID, Name: job.Name, TargetName: job.Target.Name, AssetName: assetName, Message: r.Message,
		})
	}
	return job, nil
}
