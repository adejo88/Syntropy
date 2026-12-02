-- takeover: a voucher's phone can move to a new phone (old session kicked),
-- capped per hour. strict: the first phone keeps the grant (AAA-03 behaviour).
ALTER TABLE organizations
    ADD COLUMN IF NOT EXISTS voucher_device_policy text NOT NULL DEFAULT 'takeover'
        CHECK (voucher_device_policy IN ('takeover', 'strict')),
    ADD COLUMN IF NOT EXISTS voucher_takeovers_per_hour int NOT NULL DEFAULT 3
        CHECK (voucher_takeovers_per_hour BETWEEN 0 AND 20);
