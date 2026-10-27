ALTER TABLE router_access_points DROP CONSTRAINT IF EXISTS router_access_points_address_range;
DROP INDEX IF EXISTS router_access_points_address_uidx;
ALTER TABLE router_access_points
    DROP COLUMN IF EXISTS bypass_cleared_at,
    DROP COLUMN IF EXISTS lease_applied_at,
    DROP COLUMN IF EXISTS address,
    DROP COLUMN IF EXISTS uplink_port;
