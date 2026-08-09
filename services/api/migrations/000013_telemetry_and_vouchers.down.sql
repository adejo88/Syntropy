DROP INDEX IF EXISTS idx_voucher_batches_org;
DROP INDEX IF EXISTS idx_vouchers_org_created;
DROP INDEX IF EXISTS idx_routers_telemetry_token;
ALTER TABLE routers DROP COLUMN IF EXISTS telemetry_token;
