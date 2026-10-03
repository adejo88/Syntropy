DROP INDEX IF EXISTS idx_entitlements_one_auto_renew;
DROP VIEW IF EXISTS radreply_auth;
DROP INDEX IF EXISTS idx_radacct_unfolded;
ALTER TABLE radacct DROP COLUMN IF EXISTS usage_folded_at;
ALTER TABLE entitlements DROP COLUMN IF EXISTS bytes_closed;
