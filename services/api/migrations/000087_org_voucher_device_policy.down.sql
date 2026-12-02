ALTER TABLE organizations
    DROP COLUMN IF EXISTS voucher_takeovers_per_hour,
    DROP COLUMN IF EXISTS voucher_device_policy;
