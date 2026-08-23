ALTER TABLE voucher_batches
    ADD COLUMN IF NOT EXISTS code_format JSONB NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE vouchers
    ADD COLUMN IF NOT EXISTS kind TEXT NOT NULL DEFAULT 'random'
        CHECK (kind IN ('random', 'special')),
    ADD COLUMN IF NOT EXISTS max_redemptions INT NOT NULL DEFAULT 1
        CHECK (max_redemptions >= 1),
    ADD COLUMN IF NOT EXISTS redemptions_used INT NOT NULL DEFAULT 0
        CHECK (redemptions_used >= 0),
    ADD COLUMN IF NOT EXISTS note TEXT;

CREATE TABLE customers (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    phone               TEXT NOT NULL,
    name                TEXT,
    email               TEXT,
    notes               TEXT,
    status              TEXT NOT NULL DEFAULT 'active'
                        CHECK (status IN ('active', 'blocked')),
    consent_marketing   BOOLEAN NOT NULL DEFAULT FALSE,
    created_from        TEXT NOT NULL DEFAULT 'admin'
                        CHECK (created_from IN ('portal', 'admin', 'payment', 'voucher')),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (org_id, phone)
);

CREATE INDEX idx_customers_org_updated ON customers(org_id, updated_at DESC);

ALTER TABLE entitlements
    ADD COLUMN IF NOT EXISTS customer_id UUID REFERENCES customers(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_entitlements_customer ON entitlements(customer_id)
    WHERE customer_id IS NOT NULL;

-- Backfill customers from existing entitlement phones.
INSERT INTO customers (org_id, phone, created_from)
SELECT DISTINCT e.org_id, TRIM(e.phone), 'payment'
FROM entitlements e
WHERE e.phone IS NOT NULL AND TRIM(e.phone) <> ''
ON CONFLICT (org_id, phone) DO NOTHING;

UPDATE entitlements e
SET customer_id = c.id
FROM customers c
WHERE c.org_id = e.org_id AND c.phone = TRIM(e.phone)
  AND e.phone IS NOT NULL AND TRIM(e.phone) <> ''
  AND e.customer_id IS NULL;
