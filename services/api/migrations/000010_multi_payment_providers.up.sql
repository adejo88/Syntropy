-- Multi-gateway BYOK: Paystack, Monnify, OPay

CREATE TABLE IF NOT EXISTS payment_provider_credentials (
    org_id                  UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    provider                TEXT NOT NULL
                            CHECK (provider IN ('paystack', 'monnify', 'opay')),
    enabled                 BOOLEAN NOT NULL DEFAULT false,
    environment             TEXT NOT NULL DEFAULT 'test'
                            CHECK (environment IN ('test', 'live')),
    public_config           JSONB NOT NULL DEFAULT '{}'::jsonb,
    secrets_ciphertext      BYTEA,
    secrets_dek_wrapped     BYTEA,
    secrets_kms_key_id      TEXT,
    secrets_key_version     INT,
    webhook_path_token      TEXT NOT NULL,
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by_user_id      UUID REFERENCES users(id) ON DELETE SET NULL,
    PRIMARY KEY (org_id, provider),
    CONSTRAINT payment_provider_credentials_token_unique UNIQUE (webhook_path_token)
);

CREATE INDEX IF NOT EXISTS idx_payment_provider_creds_token
    ON payment_provider_credentials(webhook_path_token);

-- Intent: generic provider + reference (keep paystack_reference for compat)
ALTER TABLE payment_intents
    ADD COLUMN IF NOT EXISTS provider TEXT NOT NULL DEFAULT 'paystack'
        CHECK (provider IN ('paystack', 'monnify', 'opay')),
    ADD COLUMN IF NOT EXISTS provider_reference TEXT,
    ADD COLUMN IF NOT EXISTS provider_metadata JSONB NOT NULL DEFAULT '{}'::jsonb;

UPDATE payment_intents
SET provider_reference = paystack_reference
WHERE provider_reference IS NULL;

-- Backfill Paystack rows from legacy table
INSERT INTO payment_provider_credentials (
    org_id, provider, enabled, environment, public_config,
    secrets_ciphertext, secrets_dek_wrapped, secrets_kms_key_id, secrets_key_version,
    webhook_path_token, updated_at, updated_by_user_id
)
SELECT
    org_id,
    'paystack',
    true,
    CASE WHEN public_key LIKE 'pk_live_%' THEN 'live' ELSE 'test' END,
    jsonb_build_object('public_key', public_key),
    secret_ciphertext,
    secret_dek_wrapped,
    kms_key_id,
    key_version,
    webhook_path_token,
    updated_at,
    updated_by_user_id
FROM paystack_credentials
ON CONFLICT (org_id, provider) DO NOTHING;

-- payments table: provider columns for ledger
ALTER TABLE payments
    ADD COLUMN IF NOT EXISTS provider TEXT NOT NULL DEFAULT 'paystack'
        CHECK (provider IN ('paystack', 'monnify', 'opay')),
    ADD COLUMN IF NOT EXISTS provider_transaction_id TEXT;

UPDATE payments
SET provider_transaction_id = paystack_transaction_id::text
WHERE provider_transaction_id IS NULL AND paystack_transaction_id IS NOT NULL;

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO syntropy_app;
  END IF;
END $$;
