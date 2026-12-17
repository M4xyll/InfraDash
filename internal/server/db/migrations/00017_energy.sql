-- +goose Up
-- Energy module (docs/api.md §11): where each server's power reading comes
-- from (its BMC through Redfish or IPMI, the rack PDU outlets it is plugged
-- into, or a fixed estimate), the readings, the energy they integrate to per
-- hour, and the electricity tariffs of each location that price it.
--
-- Costs are never stored: they are computed from energy_hourly and the
-- tariff in effect for each hour, so a corrected or back-dated tariff
-- re-prices the history it covers.

-- Rack PDUs read over SNMP. One PDU feeds several servers: its credentials
-- are entered once, here, and its outlets are mapped to servers below.
CREATE TABLE energy_pdus (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name             text NOT NULL,
    location_id      uuid REFERENCES locations(id) ON DELETE SET NULL,
    host             text NOT NULL,
    port             integer NOT NULL DEFAULT 161 CHECK (port BETWEEN 1 AND 65535),
    snmp_version     text NOT NULL CHECK (snmp_version IN ('v2c', 'v3')),
    v3_username      text NOT NULL DEFAULT '',
    v3_auth_protocol text NOT NULL DEFAULT '' CHECK (v3_auth_protocol IN ('', 'sha', 'sha256')),
    v3_priv_protocol text NOT NULL DEFAULT '' CHECK (v3_priv_protocol IN ('', 'aes')),
    -- profile picks the per-outlet active power OID; 'custom' uses
    -- oid_template ("{outlet}" placeholder) and multiplier (value × multiplier = W).
    profile          text NOT NULL CHECK (profile IN ('apc', 'raritan', 'eaton', 'custom')),
    oid_template     text NOT NULL DEFAULT '',
    multiplier       double precision NOT NULL DEFAULT 1 CHECK (multiplier > 0),
    -- AES-GCM JSON {community} (v2c) or {auth_password, priv_password} (v3),
    -- AAD "energy_pdu:<id>".
    secrets_enc      bytea,
    notes            text NOT NULL DEFAULT '',
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX energy_pdus_name_key ON energy_pdus (lower(name));

-- Power source of a server (servers only: a VM or container draw cannot be
-- measured on its own). config holds the non-secret settings of the type.
CREATE TABLE energy_sources (
    asset_id              uuid PRIMARY KEY REFERENCES assets(id) ON DELETE CASCADE,
    type                  text NOT NULL CHECK (type IN ('redfish', 'ipmi', 'pdu', 'manual')),
    enabled               boolean NOT NULL DEFAULT true,
    poll_interval_seconds integer NOT NULL DEFAULT 60 CHECK (poll_interval_seconds BETWEEN 10 AND 3600),
    config                jsonb NOT NULL DEFAULT '{}',
    secrets_enc           bytea,                      -- AES-GCM JSON {password}, AAD "energy_source:<asset id>"
    status                text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'ok', 'error')),
    last_error            text NOT NULL DEFAULT '',
    last_reading_at       timestamptz,
    last_watts            double precision,
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now()
);

-- PDU outlets feeding a 'pdu' source (two for a dual-PSU server on A/B
-- feeds). An outlet feeds a single server, so it is never counted twice.
CREATE TABLE energy_source_outlets (
    asset_id uuid NOT NULL REFERENCES energy_sources(asset_id) ON DELETE CASCADE,
    pdu_id   uuid NOT NULL REFERENCES energy_pdus(id) ON DELETE RESTRICT,
    outlet   integer NOT NULL CHECK (outlet BETWEEN 1 AND 4096),
    PRIMARY KEY (pdu_id, outlet)
);
CREATE INDEX energy_source_outlets_asset_idx ON energy_source_outlets (asset_id);

-- Raw readings (charts of the last hours), purged after
-- metrics.raw_retention_hours like the other raw samples.
CREATE TABLE energy_samples (
    asset_id uuid NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
    ts       timestamptz NOT NULL,
    watts    double precision NOT NULL CHECK (watts >= 0),
    PRIMARY KEY (asset_id, ts)
);
CREATE INDEX energy_samples_ts_idx ON energy_samples (ts);

-- Energy per server and UTC hour, integrated from consecutive readings
-- (trapezoids; a gap longer than three poll intervals is not bridged).
-- covered_seconds is the part of the hour the readings account for, which
-- the monthly forecast extrapolates from. location_id is the server's
-- location when the energy was used: it selects the tariff.
CREATE TABLE energy_hourly (
    asset_id        uuid NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
    hour            timestamptz NOT NULL,
    location_id     uuid REFERENCES locations(id) ON DELETE SET NULL,
    wh              double precision NOT NULL DEFAULT 0 CHECK (wh >= 0),
    covered_seconds integer NOT NULL DEFAULT 0 CHECK (covered_seconds BETWEEN 0 AND 3600),
    max_watts       double precision,
    PRIMARY KEY (asset_id, hour)
);
CREATE INDEX energy_hourly_hour_idx ON energy_hourly (hour);

-- Electricity price per location (NULL = default tariff for servers whose
-- location has none). Each location may use its own currency; a tariff
-- applies from effective_from (UTC day) until the next one of the same
-- location starts.
CREATE TABLE energy_tariffs (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    location_id    uuid REFERENCES locations(id) ON DELETE CASCADE,
    currency       text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    price_per_kwh  numeric(14, 6) NOT NULL CHECK (price_per_kwh >= 0),
    effective_from date NOT NULL,
    notes          text NOT NULL DEFAULT '',
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX energy_tariffs_start_key
    ON energy_tariffs (COALESCE(location_id, '00000000-0000-0000-0000-000000000000'::uuid), effective_from);

-- Read access for the built-in read roles; configuring sources (BMC and PDU
-- credentials) stays with administrators, like integrations.
UPDATE roles SET permissions = array_append(permissions, 'energy:read')
 WHERE is_system AND name IN ('operator', 'viewer') AND NOT ('energy:read' = ANY (permissions));

-- +goose Down
UPDATE roles SET permissions = array_remove(array_remove(permissions, 'energy:read'), 'energy:write')
 WHERE is_system;
DROP TABLE energy_tariffs;
DROP TABLE energy_hourly;
DROP TABLE energy_samples;
DROP TABLE energy_source_outlets;
DROP TABLE energy_sources;
DROP TABLE energy_pdus;
