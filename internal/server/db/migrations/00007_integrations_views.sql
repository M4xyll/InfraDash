-- +goose Up
-- External integrations (Proxmox agentless sync, anti-DDoS providers), DDoS data,
-- and saved topology layouts.

CREATE TABLE integrations (
    id                    uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    type                  text NOT NULL,                -- proxmox | ddos_ovh | ddos_generic_http | ddos_webhook | ...
    name                  text NOT NULL,
    config                jsonb NOT NULL DEFAULT '{}',  -- non-secret settings (validated per type)
    secret_enc            bytea,                        -- AES-GCM encrypted JSON object of secret fields
    enabled               boolean NOT NULL DEFAULT true,
    sync_interval_seconds integer NOT NULL DEFAULT 60 CHECK (sync_interval_seconds BETWEEN 15 AND 86400),
    status                text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'ok', 'error', 'disabled')),
    last_sync_at          timestamptz,
    last_error            text NOT NULL DEFAULT '',
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX integrations_name_key ON integrations (lower(name));
CREATE INDEX integrations_type_idx ON integrations (type);

CREATE TABLE ddos_events (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    integration_id uuid NOT NULL REFERENCES integrations(id) ON DELETE CASCADE,
    external_id    text NOT NULL,
    ip             inet NOT NULL,
    asset_id       uuid REFERENCES assets(id) ON DELETE SET NULL,   -- resolved through ip_addresses
    status         text NOT NULL CHECK (status IN ('active', 'ended')),
    vector         text NOT NULL DEFAULT '',                         -- e.g. "UDP flood", "SYN"
    peak_bps       bigint CHECK (peak_bps IS NULL OR peak_bps >= 0),
    peak_pps       bigint CHECK (peak_pps IS NULL OR peak_pps >= 0),
    started_at     timestamptz NOT NULL,
    ended_at       timestamptz,
    details        jsonb NOT NULL DEFAULT '{}',
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (integration_id, external_id)
);
CREATE INDEX ddos_events_status_idx ON ddos_events (status, started_at DESC);
CREATE INDEX ddos_events_ip_idx ON ddos_events (ip);
CREATE INDEX ddos_events_started_idx ON ddos_events (started_at DESC);

CREATE TABLE ddos_protected_ips (
    integration_id uuid NOT NULL REFERENCES integrations(id) ON DELETE CASCADE,
    ip             inet NOT NULL,                  -- address or block
    asset_id       uuid REFERENCES assets(id) ON DELETE SET NULL,
    mitigation     text NOT NULL DEFAULT 'unknown' CHECK (mitigation IN ('auto', 'permanent', 'off', 'unknown')),
    under_attack   boolean NOT NULL DEFAULT false,
    updated_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (integration_id, ip)
);

CREATE TABLE topology_layouts (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL,
    is_default boolean NOT NULL DEFAULT false,
    positions  jsonb NOT NULL DEFAULT '{}',   -- {"<node id>": {"x": 0, "y": 0}}
    viewport   jsonb NOT NULL DEFAULT '{}',   -- {"x": 0, "y": 0, "zoom": 1}
    options    jsonb NOT NULL DEFAULT '{}',   -- {"direction": "DOWN", "show_containers": true, ...}
    created_by uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX topology_layouts_name_key ON topology_layouts (lower(name));
CREATE UNIQUE INDEX topology_layouts_default_key ON topology_layouts (is_default) WHERE is_default;

-- +goose Down
DROP TABLE topology_layouts;
DROP TABLE ddos_protected_ips;
DROP TABLE ddos_events;
DROP TABLE integrations;
