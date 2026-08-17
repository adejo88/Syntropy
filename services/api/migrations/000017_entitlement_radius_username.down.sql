DROP INDEX IF EXISTS idx_entitlements_radius_username;
ALTER TABLE entitlements DROP COLUMN IF EXISTS radius_username;
