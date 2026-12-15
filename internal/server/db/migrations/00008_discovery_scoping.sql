-- +goose Up
-- Discovery hardening (docs/agent-protocol.md §5-6).

-- Start of the absence grace period of a discovered guest missing from its
-- node's complete guest list: it is only marked 'missing' once the grace has
-- elapsed, so a live migration reported by the source node first does not
-- raise a false DOWN. NULL while the guest is reported.
ALTER TABLE assets ADD COLUMN absent_since timestamptz;

-- Docker container ids are only unique per daemon: references are now stored
-- namespaced with the host's asset id ("agent:<asset_id>:docker:<id>"), like
-- ZFS pools, so a host can never claim another host's container.
UPDATE assets SET external_ref = 'agent:' || parent_id::text || ':' || external_ref
WHERE kind = 'container' AND parent_id IS NOT NULL AND starts_with(external_ref, 'docker:');

-- +goose Down
-- Containers sharing an id across hosts keep their namespaced reference (one
-- of them only can take the global one back).
UPDATE assets AS a SET external_ref = x.ref
FROM (
    SELECT id, ref, row_number() OVER (PARTITION BY ref ORDER BY id) AS n
    FROM (
        SELECT id, substr(external_ref, length('agent:' || parent_id::text || ':') + 1) AS ref
        FROM assets
        WHERE kind = 'container' AND parent_id IS NOT NULL
          AND starts_with(external_ref, 'agent:' || parent_id::text || ':docker:')
    ) s
) x
WHERE a.id = x.id AND x.n = 1
  AND NOT EXISTS (SELECT 1 FROM assets o WHERE o.external_ref = x.ref);
ALTER TABLE assets DROP COLUMN absent_since;
