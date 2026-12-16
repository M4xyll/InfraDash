-- +goose Up
-- Standalone VMs: a VM hosted at an external provider (VPS) has no host
-- server inside InfraDash. Only containers keep a mandatory parent (a Docker
-- container always runs on something InfraDash knows).
ALTER TABLE assets DROP CONSTRAINT assets_child_has_parent;
ALTER TABLE assets ADD CONSTRAINT assets_child_has_parent
    CHECK (kind <> 'container' OR parent_id IS NOT NULL);

-- +goose Down
ALTER TABLE assets DROP CONSTRAINT assets_child_has_parent;
ALTER TABLE assets ADD CONSTRAINT assets_child_has_parent
    CHECK (kind = 'server' OR parent_id IS NOT NULL);
