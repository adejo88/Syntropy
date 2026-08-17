ALTER TABLE payment_intents
    ADD COLUMN IF NOT EXISTS handoff_token_hash BYTEA;

ALTER TABLE entitlements
    ADD COLUMN IF NOT EXISTS handoff_token_hash BYTEA;

CREATE INDEX IF NOT EXISTS idx_entitlements_handoff
    ON entitlements (id)
    WHERE handoff_token_hash IS NOT NULL;
