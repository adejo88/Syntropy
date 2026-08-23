ALTER TABLE entitlements DROP COLUMN IF EXISTS customer_id;
DROP TABLE IF EXISTS customers;
ALTER TABLE vouchers
    DROP COLUMN IF EXISTS kind,
    DROP COLUMN IF EXISTS max_redemptions,
    DROP COLUMN IF EXISTS redemptions_used,
    DROP COLUMN IF EXISTS note;
ALTER TABLE voucher_batches DROP COLUMN IF EXISTS code_format;
