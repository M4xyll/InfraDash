-- +goose Up
-- backup_targets.asset_id is ON DELETE SET NULL, but an agent-measured target
-- needs an asset (backup_targets_agent_needs_asset): deleting its server,
-- directly or through a parent's cascade, failed on that check. The target
-- now becomes manually sized instead, keeping its last measured capacity
-- (and its mountpoint, so it can be pointed at another server).
-- +goose StatementBegin
CREATE FUNCTION backup_targets_release_on_asset_delete() RETURNS trigger AS $$
BEGIN
    UPDATE backup_targets SET capacity_source = 'manual', updated_at = now()
    WHERE asset_id = OLD.id AND capacity_source = 'agent';
    RETURN OLD;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER assets_release_backup_targets
    BEFORE DELETE ON assets
    FOR EACH ROW EXECUTE FUNCTION backup_targets_release_on_asset_delete();

-- +goose Down
DROP TRIGGER assets_release_backup_targets ON assets;
DROP FUNCTION backup_targets_release_on_asset_delete();
