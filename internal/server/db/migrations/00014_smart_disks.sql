-- +goose Up
-- SMART disk health: snapshots reported by agents with the `smart`
-- capability, and self-tests requested from the UI.

CREATE TABLE asset_disks (
    asset_id         uuid NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
    device           text NOT NULL, -- /dev/sda, /dev/nvme0n1…
    model            text NOT NULL DEFAULT '',
    serial           text NOT NULL DEFAULT '',
    health           text NOT NULL DEFAULT 'unknown'
                     CHECK (health IN ('passed', 'failed', 'unknown')),
    temperature_c    int,
    power_on_hours   bigint,
    last_test_type   text NOT NULL DEFAULT '',
    last_test_status text NOT NULL DEFAULT '',
    last_test_hours  bigint,
    updated_at       timestamptz NOT NULL,
    PRIMARY KEY (asset_id, device)
);

CREATE TABLE asset_smart_tests (
    id            uuid PRIMARY KEY,
    asset_id      uuid NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
    device        text NOT NULL,
    type          text NOT NULL CHECK (type IN ('short', 'long')),
    status        text NOT NULL DEFAULT 'requested'
                  CHECK (status IN ('requested', 'done', 'failed', 'expired')),
    requested_by  uuid REFERENCES users(id) ON DELETE SET NULL,
    requested_at  timestamptz NOT NULL,
    delivered_at  timestamptz,
    result_at     timestamptz,
    result_status text NOT NULL DEFAULT '',
    result_hours  bigint
);

CREATE INDEX asset_smart_tests_pending ON asset_smart_tests (asset_id, status)
    WHERE status = 'requested';
CREATE INDEX asset_smart_tests_history ON asset_smart_tests (asset_id, requested_at DESC);

-- +goose Down
DROP INDEX asset_smart_tests_history;
DROP INDEX asset_smart_tests_pending;
DROP TABLE asset_smart_tests;
DROP TABLE asset_disks;
