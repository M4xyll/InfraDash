-- +goose Up
-- IP address management. "free" addresses are implicit: any host address inside a
-- subnet that has no row in ip_addresses.

CREATE TABLE ip_subnets (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    cidr               cidr NOT NULL UNIQUE,
    name               text NOT NULL DEFAULT '',
    description        text NOT NULL DEFAULT '',
    location_id        uuid REFERENCES locations(id) ON DELETE SET NULL,
    routed_to_asset_id uuid REFERENCES assets(id) ON DELETE SET NULL, -- e.g. failover block routed to a server
    vlan_id            integer CHECK (vlan_id IS NULL OR vlan_id BETWEEN 1 AND 4094),
    gateway            inet,
    dns_servers        inet[] NOT NULL DEFAULT '{}',
    is_public          boolean NOT NULL DEFAULT false,
    tags               text[] NOT NULL DEFAULT '{}',
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ip_subnets_cidr_gist ON ip_subnets USING gist (cidr inet_ops);
CREATE INDEX ip_subnets_location_idx ON ip_subnets (location_id);

CREATE TABLE ip_addresses (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    subnet_id      uuid REFERENCES ip_subnets(id) ON DELETE CASCADE, -- most specific containing subnet (nullable)
    address        inet NOT NULL,                     -- host address (/32 or /128)
    status         text NOT NULL CHECK (status IN ('assigned', 'reserved', 'dhcp', 'deprecated')),
    asset_id       uuid REFERENCES assets(id) ON DELETE SET NULL,
    interface_name text NOT NULL DEFAULT '',
    is_primary     boolean NOT NULL DEFAULT false,
    dns_name       text NOT NULL DEFAULT '',
    mac            text NOT NULL DEFAULT '',
    description    text NOT NULL DEFAULT '',
    reserved_until timestamptz,
    source         text NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'agent', 'proxmox')),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ip_addresses_host_only CHECK (masklen(address) = CASE WHEN family(address) = 4 THEN 32 ELSE 128 END)
);
CREATE UNIQUE INDEX ip_addresses_address_key ON ip_addresses (address);
CREATE INDEX ip_addresses_subnet_idx ON ip_addresses (subnet_id);
CREATE INDEX ip_addresses_asset_idx ON ip_addresses (asset_id);
CREATE INDEX ip_addresses_status_idx ON ip_addresses (status);
-- at most one primary address per asset and family
CREATE UNIQUE INDEX ip_addresses_primary_key ON ip_addresses (asset_id, family(address)) WHERE is_primary AND asset_id IS NOT NULL;

-- When an asset is deleted (directly or by cascade), its *assigned* addresses are
-- released (deleted); other statuses (reserved, dhcp...) are kept but unlinked.
-- +goose StatementBegin
CREATE FUNCTION ip_addresses_release_on_asset_delete() RETURNS trigger AS $$
BEGIN
    DELETE FROM ip_addresses WHERE asset_id = OLD.id AND status = 'assigned';
    UPDATE ip_addresses SET asset_id = NULL, is_primary = false, updated_at = now() WHERE asset_id = OLD.id;
    RETURN OLD;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER assets_release_ips
    BEFORE DELETE ON assets
    FOR EACH ROW EXECUTE FUNCTION ip_addresses_release_on_asset_delete();

-- +goose Down
DROP TRIGGER assets_release_ips ON assets;
DROP FUNCTION ip_addresses_release_on_asset_delete();
DROP TABLE ip_addresses;
DROP TABLE ip_subnets;
