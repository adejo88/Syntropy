-- Remove Nomba from supported payment providers.
-- NOTE: If any org has stored Nomba credentials or Nomba intents exist,
-- this down migration will fail until those rows are removed.

ALTER TABLE payment_provider_credentials
    DROP CONSTRAINT IF EXISTS payment_provider_credentials_provider_check,
    ADD CONSTRAINT payment_provider_credentials_provider_check
        CHECK (provider IN ('paystack', 'monnify', 'opay'));

ALTER TABLE payment_intents
    DROP CONSTRAINT IF EXISTS payment_intents_provider_check,
    ADD CONSTRAINT payment_intents_provider_check
        CHECK (provider IN ('paystack', 'monnify', 'opay'));

ALTER TABLE payments
    DROP CONSTRAINT IF EXISTS payments_provider_check,
    ADD CONSTRAINT payments_provider_check
        CHECK (provider IN ('paystack', 'monnify', 'opay'));
