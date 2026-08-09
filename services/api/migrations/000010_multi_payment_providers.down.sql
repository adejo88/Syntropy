ALTER TABLE payments DROP COLUMN IF EXISTS provider_transaction_id;
ALTER TABLE payments DROP COLUMN IF EXISTS provider;

ALTER TABLE payment_intents DROP COLUMN IF EXISTS provider_metadata;
ALTER TABLE payment_intents DROP COLUMN IF EXISTS provider_reference;
ALTER TABLE payment_intents DROP COLUMN IF EXISTS provider;

DROP TABLE IF EXISTS payment_provider_credentials;
