-- HP-22/23: customer wallet (kobo) + opt-in auto-renewal.
ALTER TABLE customers
    ADD COLUMN IF NOT EXISTS balance_kobo BIGINT NOT NULL DEFAULT 0 CHECK (balance_kobo >= 0),
    ADD COLUMN IF NOT EXISTS auto_renew BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE IF NOT EXISTS customer_wallet_txns (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    customer_id     UUID NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    delta_kobo      BIGINT NOT NULL CHECK (delta_kobo <> 0),
    kind            TEXT NOT NULL CHECK (kind IN ('topup','renewal','adjustment','refund')),
    idempotency_key TEXT UNIQUE,
    entitlement_id  UUID,
    note            TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_wallet_txns_customer ON customer_wallet_txns(customer_id, created_at DESC);
