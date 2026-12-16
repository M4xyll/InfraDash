-- +goose Up
-- Tombstones of discovered assets (containers, guests, storage pools) the
-- user deleted from the inventory UI: discovery must not re-create them on
-- the next inventory report. Rows are keyed by external_ref (the stable key
-- reconciliation uses) and never expire.

CREATE TABLE deleted_discovered_assets (
    external_ref text PRIMARY KEY,
    kind         text NOT NULL,
    name         text NOT NULL DEFAULT '',
    deleted_at   timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE deleted_discovered_assets;
