-- +goose Up
-- Active checks (ICMP/TCP/HTTP), results, status history and notification channels.

CREATE TABLE monitors (
    id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    asset_id             uuid REFERENCES assets(id) ON DELETE CASCADE,   -- optional: contributes to asset status
    name                 text NOT NULL,
    type                 text NOT NULL CHECK (type IN ('icmp', 'tcp', 'http')),
    target               text NOT NULL,                  -- host/IP (icmp, tcp) or URL (http)
    port                 integer CHECK (port IS NULL OR port BETWEEN 1 AND 65535),
    interval_seconds     integer NOT NULL DEFAULT 30 CHECK (interval_seconds BETWEEN 10 AND 86400),
    timeout_ms           integer NOT NULL DEFAULT 5000 CHECK (timeout_ms BETWEEN 100 AND 60000),
    failure_threshold    integer NOT NULL DEFAULT 3 CHECK (failure_threshold BETWEEN 1 AND 20),
    http_method          text NOT NULL DEFAULT 'GET' CHECK (http_method IN ('GET', 'HEAD', 'POST')),
    expected_status      text NOT NULL DEFAULT '200-399',   -- "200", "200-299", "200,204,301-302"
    http_keyword         text NOT NULL DEFAULT '',          -- body must contain (GET/POST)
    verify_tls           boolean NOT NULL DEFAULT true,
    enabled              boolean NOT NULL DEFAULT true,
    status               text NOT NULL DEFAULT 'unknown' CHECK (status IN ('up', 'down', 'unknown', 'paused')),
    consecutive_failures integer NOT NULL DEFAULT 0,
    last_checked_at      timestamptz,
    last_latency_ms      real,
    last_error           text NOT NULL DEFAULT '',
    status_changed_at    timestamptz,
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX monitors_asset_idx ON monitors (asset_id);

-- Retention: settings monitoring.results_retention_days.
CREATE TABLE monitor_results (
    monitor_id uuid NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    ts         timestamptz NOT NULL,
    ok         boolean NOT NULL,
    latency_ms real,
    error      text NOT NULL DEFAULT '',
    PRIMARY KEY (monitor_id, ts)
);
CREATE INDEX monitor_results_ts_idx ON monitor_results (ts);

-- Status transitions of assets (asset_id set) and monitors (monitor_id set).
CREATE TABLE status_events (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    asset_id    uuid REFERENCES assets(id) ON DELETE CASCADE,
    monitor_id  uuid REFERENCES monitors(id) ON DELETE CASCADE,
    from_status text NOT NULL,
    to_status   text NOT NULL,
    reason      text NOT NULL DEFAULT '',
    occurred_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT status_events_subject CHECK (asset_id IS NOT NULL OR monitor_id IS NOT NULL)
);
CREATE INDEX status_events_asset_idx ON status_events (asset_id, occurred_at DESC);
CREATE INDEX status_events_monitor_idx ON status_events (monitor_id, occurred_at DESC);
CREATE INDEX status_events_time_idx ON status_events (occurred_at DESC);

CREATE TABLE notification_channels (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name         text NOT NULL,
    type         text NOT NULL CHECK (type IN ('webhook', 'discord', 'slack', 'telegram')),
    config       jsonb NOT NULL DEFAULT '{}',   -- non-secret settings
    secret_enc   bytea,                         -- AES-GCM encrypted JSON object (URLs, tokens)
    events       text[] NOT NULL DEFAULT '{}',  -- subscribed notification events
    enabled      boolean NOT NULL DEFAULT true,
    last_sent_at timestamptz,
    last_error   text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX notification_channels_name_key ON notification_channels (lower(name));

-- +goose Down
DROP TABLE notification_channels;
DROP TABLE status_events;
DROP TABLE monitor_results;
DROP TABLE monitors;
