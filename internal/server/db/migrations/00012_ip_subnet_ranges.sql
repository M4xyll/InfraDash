-- +goose Up
-- Owned ranges of a subnet: when a subnet has at least one range, only the
-- addresses inside those ranges are ours to hand out (a rented block whose
-- operator only assigned part of it). Addresses of the subnet outside every
-- range are "not ours": never allocated, never listed as free. Recorded rows
-- outside the ranges (created before, or discovered) are kept untouched.
CREATE TABLE ip_subnet_ranges (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    subnet_id   uuid NOT NULL REFERENCES ip_subnets(id) ON DELETE CASCADE,
    first       inet NOT NULL,
    last        inet NOT NULL,
    description text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ip_subnet_ranges_ordered CHECK (first <= last),
    CONSTRAINT ip_subnet_ranges_same_family CHECK (family(first) = family(last))
);
CREATE INDEX ip_subnet_ranges_subnet_idx ON ip_subnet_ranges (subnet_id, first);

-- +goose Down
DROP TABLE ip_subnet_ranges;
