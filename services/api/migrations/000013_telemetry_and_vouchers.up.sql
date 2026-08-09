-- Edge telemetry path token + voucher list convenience indexes
ALTER TABLE routers ADD COLUMN IF NOT EXISTS telemetry_token TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS idx_routers_telemetry_token
  ON routers (telemetry_token) WHERE telemetry_token IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_vouchers_org_created ON vouchers (org_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_voucher_batches_org ON voucher_batches (org_id, created_at DESC);
