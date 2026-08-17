DROP INDEX IF EXISTS idx_entitlements_handoff;
ALTER TABLE entitlements DROP COLUMN IF EXISTS handoff_token_hash;
ALTER TABLE payment_intents DROP COLUMN IF EXISTS handoff_token_hash;
