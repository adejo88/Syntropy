-- Payment fulfillment (this-device session vs buy-a-voucher) + encrypted unused codes.

ALTER TABLE payment_intents
    ADD COLUMN IF NOT EXISTS fulfillment TEXT NOT NULL DEFAULT 'session',
    ADD COLUMN IF NOT EXISTS voucher_id UUID REFERENCES vouchers(id),
    ADD COLUMN IF NOT EXISTS voucher_revealed_at TIMESTAMPTZ;

ALTER TABLE payment_intents DROP CONSTRAINT IF EXISTS payment_intents_fulfillment_check;
ALTER TABLE payment_intents
    ADD CONSTRAINT payment_intents_fulfillment_check
    CHECK (fulfillment IN ('session', 'voucher'));

ALTER TABLE vouchers
    ADD COLUMN IF NOT EXISTS code_ciphertext BYTEA,
    ADD COLUMN IF NOT EXISTS code_dek_wrapped BYTEA,
    ADD COLUMN IF NOT EXISTS code_kms_key_id TEXT,
    ADD COLUMN IF NOT EXISTS code_key_version INT;

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO syntropy_app;
  END IF;
END $$;
