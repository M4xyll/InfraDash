-- +goose Up
-- Recurring weekly maintenance windows: while a window is active, its asset
-- is evaluated as "maintenance" by the status engine (expected work does not
-- raise problems nor notifications). Times are UTC.
CREATE TABLE maintenance_windows (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    asset_id         uuid NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
    name             text NOT NULL,
    weekdays         integer[] NOT NULL DEFAULT '{0,1,2,3,4,5,6}',
                 -- 0 = Sunday .. 6 = Saturday
    start_minute     integer NOT NULL CHECK (start_minute BETWEEN 0 AND 1439),
    duration_minutes integer NOT NULL CHECK (duration_minutes BETWEEN 1 AND 1440),
    enabled          boolean NOT NULL DEFAULT true,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX maintenance_windows_asset_idx ON maintenance_windows (asset_id);

-- minute_of_day(t): minutes since midnight UTC, used by the status engine to
-- match the current time against a window (which may wrap past midnight).
CREATE FUNCTION minute_of_day(t timestamptz) RETURNS int
LANGUAGE sql STABLE PARALLEL SAFE AS
$$ SELECT (extract(hour FROM t AT TIME ZONE 'UTC') * 60
         + extract(minute FROM t AT TIME ZONE 'UTC'))::int $$;

-- +goose Down
DROP FUNCTION minute_of_day(timestamptz);
DROP TABLE maintenance_windows;
