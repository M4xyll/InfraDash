-- +goose Up
-- Agents, enrollment, latest host facts (interfaces, filesystems) and metric series.

CREATE TABLE agent_enrollment_tokens (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name            text NOT NULL DEFAULT '',
    token_prefix    text NOT NULL,
    token_hash      bytea NOT NULL UNIQUE,                               -- sha256(ide_... token)
    asset_id        uuid REFERENCES assets(id) ON DELETE CASCADE,        -- bind enrolment to an existing asset
    asset_kind      text NOT NULL DEFAULT 'server' CHECK (asset_kind IN ('server', 'vm')),
    parent_asset_id uuid REFERENCES assets(id) ON DELETE SET NULL,       -- asset_kind=vm: hosting server
    location_id     uuid REFERENCES locations(id) ON DELETE SET NULL,
    max_uses        integer NOT NULL DEFAULT 1 CHECK (max_uses BETWEEN 1 AND 1000),
    use_count       integer NOT NULL DEFAULT 0 CHECK (use_count >= 0),
    expires_at      timestamptz NOT NULL,
    revoked_at      timestamptz,
    created_by      uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE agents (
    id                      uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    asset_id                uuid NOT NULL UNIQUE REFERENCES assets(id) ON DELETE CASCADE,
    token_prefix            text NOT NULL,
    token_hash              bytea NOT NULL UNIQUE,                       -- sha256(ida_... token)
    status                  text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'revoked')),
    version                 text NOT NULL DEFAULT '',
    protocol_version        integer NOT NULL DEFAULT 1,
    os                      text NOT NULL DEFAULT '',
    arch                    text NOT NULL DEFAULT '',
    hostname                text NOT NULL DEFAULT '',
    machine_id              text NOT NULL DEFAULT '',
    capabilities            text[] NOT NULL DEFAULT '{}',                -- docker, proxmox, zfs
    report_interval_seconds integer NOT NULL DEFAULT 10 CHECK (report_interval_seconds BETWEEN 5 AND 3600),
    collect_docker          boolean NOT NULL DEFAULT true,
    collect_proxmox         boolean NOT NULL DEFAULT true,
    last_seen_at            timestamptz,
    last_ip                 inet,
    last_inventory_at       timestamptz,
    enrolled_via            uuid REFERENCES agent_enrollment_tokens(id) ON DELETE SET NULL,
    created_at              timestamptz NOT NULL DEFAULT now(),
    updated_at              timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX agents_status_idx ON agents (status);

-- Latest known network interfaces of an asset (overwritten on each inventory/report).
CREATE TABLE asset_interfaces (
    asset_id   uuid NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
    name       text NOT NULL,
    mac        text NOT NULL DEFAULT '',
    addresses  text[] NOT NULL DEFAULT '{}',   -- CIDR notation
    mtu        integer,
    speed_mbps integer,
    is_up      boolean NOT NULL DEFAULT false,
    is_uplink  boolean NOT NULL DEFAULT false, -- carries the default route
    is_virtual boolean NOT NULL DEFAULT false,
    rx_bps     bigint NOT NULL DEFAULT 0,
    tx_bps     bigint NOT NULL DEFAULT 0,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (asset_id, name)
);

-- Latest known filesystems of an asset.
CREATE TABLE asset_filesystems (
    asset_id    uuid NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
    mountpoint  text NOT NULL,
    device      text NOT NULL DEFAULT '',
    fstype      text NOT NULL DEFAULT '',
    total_bytes bigint NOT NULL DEFAULT 0,
    used_bytes  bigint NOT NULL DEFAULT 0,
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (asset_id, mountpoint)
);

-- Raw samples (~every report interval). Retention: settings metrics.raw_retention_hours.
CREATE TABLE metric_samples (
    asset_id   uuid NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
    ts         timestamptz NOT NULL,
    cpu_pct    real,
    mem_used   bigint,
    mem_total  bigint,
    swap_used  bigint,
    disk_used  bigint,
    disk_total bigint,
    load1      real,
    net_rx_bps bigint,   -- uplink receive rate (bits/s)
    net_tx_bps bigint,   -- uplink transmit rate (bits/s)
    uptime_s   bigint,
    PRIMARY KEY (asset_id, ts)
);
CREATE INDEX metric_samples_ts_idx ON metric_samples (ts);

-- 5-minute rollups. Retention: settings metrics.rollup_retention_days.
CREATE TABLE metric_rollups (
    asset_id       uuid NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
    bucket         timestamptz NOT NULL,   -- bucket start (aligned on 5 minutes)
    samples        integer NOT NULL,
    cpu_pct_avg    real,
    cpu_pct_max    real,
    mem_used_avg   bigint,
    mem_total      bigint,
    disk_used_avg  bigint,
    disk_total     bigint,
    net_rx_bps_avg bigint,
    net_rx_bps_max bigint,
    net_tx_bps_avg bigint,
    net_tx_bps_max bigint,
    PRIMARY KEY (asset_id, bucket)
);
CREATE INDEX metric_rollups_bucket_idx ON metric_rollups (bucket);

-- +goose Down
DROP TABLE metric_rollups;
DROP TABLE metric_samples;
DROP TABLE asset_filesystems;
DROP TABLE asset_interfaces;
DROP TABLE agents;
DROP TABLE agent_enrollment_tokens;
