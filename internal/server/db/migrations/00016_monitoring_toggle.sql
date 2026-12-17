-- +goose Up
-- Per-asset monitoring toggle: a disabled asset keeps its inventory and
-- metrics (agents and monitors keep reporting) but the status engine
-- evaluates it as "monitoring_off": it never raises up/down alerts.

ALTER TABLE assets ADD COLUMN monitoring boolean NOT NULL DEFAULT true;

ALTER TABLE assets DROP CONSTRAINT assets_status_check;
ALTER TABLE assets ADD CONSTRAINT assets_status_check
    CHECK (status IN ('up', 'down', 'degraded', 'unknown', 'maintenance', 'monitoring_off'));

-- +goose Down
ALTER TABLE assets DROP CONSTRAINT assets_status_check;
ALTER TABLE assets ADD CONSTRAINT assets_status_check
    CHECK (status IN ('up', 'down', 'degraded', 'unknown', 'maintenance'));
ALTER TABLE assets DROP COLUMN monitoring;
