-- +goose Up
-- Storage pools (capacity + usage), allocations (disks/volumes given to assets),
-- backup targets (capacity) and backup jobs (what is backed up where).

CREATE TABLE storage_pools (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    asset_id     uuid REFERENCES assets(id) ON DELETE CASCADE,       -- hosting server; NULL = standalone (SAN/NAS/shared)
    location_id  uuid REFERENCES locations(id) ON DELETE SET NULL,
    name         text NOT NULL,
    type         text NOT NULL DEFAULT 'other' CHECK (type IN (
                     'local', 'dir', 'lvm', 'lvm-thin', 'zfs', 'ceph', 'nfs', 'cifs',
                     'iscsi', 'btrfs', 'san', 'nas', 'pbs', 'other')),
    total_bytes  bigint NOT NULL DEFAULT 0 CHECK (total_bytes >= 0),
    used_bytes   bigint NOT NULL DEFAULT 0 CHECK (used_bytes >= 0),
    shared       boolean NOT NULL DEFAULT false,
    content      text[] NOT NULL DEFAULT '{}',   -- images, rootdir, backup, iso, vztmpl, snippets...
    enabled      boolean NOT NULL DEFAULT true,
    source       text NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'agent', 'proxmox')),
    external_ref text,
    notes        text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX storage_pools_asset_idx ON storage_pools (asset_id);
CREATE UNIQUE INDEX storage_pools_external_ref_key ON storage_pools (external_ref) WHERE external_ref IS NOT NULL;

CREATE TABLE storage_allocations (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    pool_id      uuid NOT NULL REFERENCES storage_pools(id) ON DELETE CASCADE,
    asset_id     uuid REFERENCES assets(id) ON DELETE CASCADE,       -- consumer (vm/container/server)
    name         text NOT NULL DEFAULT '',                           -- e.g. vm-101-disk-0
    size_bytes   bigint NOT NULL DEFAULT 0 CHECK (size_bytes >= 0),
    source       text NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'agent', 'proxmox')),
    external_ref text,
    notes        text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX storage_allocations_pool_idx ON storage_allocations (pool_id);
CREATE INDEX storage_allocations_asset_idx ON storage_allocations (asset_id);
CREATE UNIQUE INDEX storage_allocations_external_ref_key ON storage_allocations (external_ref) WHERE external_ref IS NOT NULL;

CREATE TABLE backup_targets (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name               text NOT NULL,
    type               text NOT NULL CHECK (type IN ('pbs', 'storage_box', 's3', 'nfs', 'smb', 'sftp', 'server', 'other')),
    asset_id           uuid REFERENCES assets(id) ON DELETE SET NULL,   -- when the target is an inventoried server
    location_id        uuid REFERENCES locations(id) ON DELETE SET NULL,
    provider           text NOT NULL DEFAULT '',
    endpoint           text NOT NULL DEFAULT '',                        -- informational: host / bucket / URL, never credentials
    capacity_source    text NOT NULL DEFAULT 'manual' CHECK (capacity_source IN ('manual', 'agent')),
    mountpoint         text NOT NULL DEFAULT '',                        -- capacity_source=agent: filesystem on asset_id to read
    total_bytes        bigint NOT NULL DEFAULT 0 CHECK (total_bytes >= 0),
    used_bytes         bigint NOT NULL DEFAULT 0 CHECK (used_bytes >= 0),
    warn_threshold_pct integer NOT NULL DEFAULT 85 CHECK (warn_threshold_pct BETWEEN 1 AND 100),
    notes              text NOT NULL DEFAULT '',
    capacity_updated_at timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT backup_targets_agent_needs_asset CHECK (capacity_source <> 'agent' OR (asset_id IS NOT NULL AND mountpoint <> ''))
);
CREATE UNIQUE INDEX backup_targets_name_key ON backup_targets (lower(name));

CREATE TABLE backup_jobs (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    target_id       uuid NOT NULL REFERENCES backup_targets(id) ON DELETE CASCADE,
    asset_id        uuid REFERENCES assets(id) ON DELETE CASCADE,       -- protected asset
    name            text NOT NULL,
    schedule        text NOT NULL DEFAULT '',                           -- informational (cron or human text)
    retention       text NOT NULL DEFAULT '',
    enabled         boolean NOT NULL DEFAULT true,
    last_run_at     timestamptz,
    last_status     text NOT NULL DEFAULT 'unknown'
                    CHECK (last_status IN ('success', 'warning', 'failed', 'running', 'unknown')),
    last_size_bytes bigint CHECK (last_size_bytes IS NULL OR last_size_bytes >= 0),
    last_message    text NOT NULL DEFAULT '',
    notes           text NOT NULL DEFAULT '',
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX backup_jobs_target_idx ON backup_jobs (target_id);
CREATE INDEX backup_jobs_asset_idx ON backup_jobs (asset_id);

-- +goose Down
DROP TABLE backup_jobs;
DROP TABLE backup_targets;
DROP TABLE storage_allocations;
DROP TABLE storage_pools;
