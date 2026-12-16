-- +goose Up
-- Inventory: locations and the unified asset tree (server > vm > container).

CREATE TABLE locations (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name         text NOT NULL,
    kind         text NOT NULL DEFAULT 'datacenter'
                 CHECK (kind IN ('datacenter', 'homelab', 'office', 'cloud', 'colocation', 'other')),
    provider     text NOT NULL DEFAULT '',
    address      text NOT NULL DEFAULT '',
    city         text NOT NULL DEFAULT '',
    country_code text NOT NULL DEFAULT '' CHECK (country_code = '' OR country_code ~ '^[A-Z]{2}$'),
    notes        text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX locations_name_key ON locations (lower(name));

-- kind/parent rules (enforced in the inventory service):
--   server    : parent_id IS NULL
--   vm        : parent is a server, or no parent (external VPS)
--   container : parent is a server or a vm (required)
CREATE TABLE assets (
    id                      uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    kind                    text NOT NULL CHECK (kind IN ('server', 'vm', 'container')),
    -- server: dedicated|baremetal|nas|backup|other ; vm: vps|vds|vm|lxc ; container: docker|podman|other
    subtype                 text NOT NULL DEFAULT '',
    parent_id               uuid REFERENCES assets(id) ON DELETE CASCADE,
    location_id             uuid REFERENCES locations(id) ON DELETE SET NULL,
    name                    text NOT NULL,
    hostname                text NOT NULL DEFAULT '',
    description             text NOT NULL DEFAULT '',
    tags                    text[] NOT NULL DEFAULT '{}',
    provider                text NOT NULL DEFAULT '',
    os                      text NOT NULL DEFAULT '',
    cpu_model               text NOT NULL DEFAULT '',
    cpu_cores               integer CHECK (cpu_cores IS NULL OR cpu_cores >= 0),
    memory_bytes            bigint CHECK (memory_bytes IS NULL OR memory_bytes >= 0),
    disk_bytes              bigint CHECK (disk_bytes IS NULL OR disk_bytes >= 0),
    bandwidth_capacity_mbps integer CHECK (bandwidth_capacity_mbps IS NULL OR bandwidth_capacity_mbps >= 0),
    hypervisor              text NOT NULL DEFAULT '',   -- servers: '', proxmox, esxi, hyperv, kvm, xen, other
    image                   text NOT NULL DEFAULT '',   -- containers
    source                  text NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'agent', 'proxmox')),
    external_ref            text,                       -- see docs/agent-protocol.md §5
    discovered_state        text NOT NULL DEFAULT '',   -- running|stopped|paused|exited|missing|...
    status                  text NOT NULL DEFAULT 'unknown'
                            CHECK (status IN ('up', 'down', 'degraded', 'unknown', 'maintenance')),
    status_reason           text NOT NULL DEFAULT '',
    status_changed_at       timestamptz,
    maintenance             boolean NOT NULL DEFAULT false,
    monthly_cost_cents      integer CHECK (monthly_cost_cents IS NULL OR monthly_cost_cents >= 0),
    currency                text NOT NULL DEFAULT '',
    management_url          text NOT NULL DEFAULT '',   -- IPMI / panel / hypervisor UI link (no credentials)
    attributes              jsonb NOT NULL DEFAULT '{}', -- user-defined custom fields: {"key": "string value"}
    created_at              timestamptz NOT NULL DEFAULT now(),
    updated_at              timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT assets_no_self_parent CHECK (parent_id IS NULL OR parent_id <> id),
    CONSTRAINT assets_server_no_parent CHECK (kind <> 'server' OR parent_id IS NULL),
    CONSTRAINT assets_child_has_parent CHECK (kind = 'server' OR parent_id IS NOT NULL)
);
CREATE INDEX assets_kind_idx ON assets (kind);
CREATE INDEX assets_parent_idx ON assets (parent_id);
CREATE INDEX assets_location_idx ON assets (location_id);
CREATE INDEX assets_status_idx ON assets (status);
CREATE INDEX assets_tags_idx ON assets USING gin (tags);
CREATE INDEX assets_name_idx ON assets (lower(name));
CREATE UNIQUE INDEX assets_external_ref_key ON assets (external_ref) WHERE external_ref IS NOT NULL;

-- +goose Down
DROP TABLE assets;
DROP TABLE locations;
