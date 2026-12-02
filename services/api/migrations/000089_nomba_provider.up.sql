-- Add Nomba as a supported payment provider.

ALTER TABLE payment_provider_credentials
    DROP CONSTRAINT IF EXISTS payment_provider_credentials_provider_check,
    ADD CONSTRAINT payment_provider_credentials_provider_check
        CHECK (provider IN ('paystack', 'monnify', 'opay', 'nomba'));

ALTER TABLE payment_intents
    DROP CONSTRAINT IF EXISTS payment_intents_provider_check,
    ADD CONSTRAINT payment_intents_provider_check
        CHECK (provider IN ('paystack', 'monnify', 'opay', 'nomba'));

ALTER TABLE payments
    DROP CONSTRAINT IF EXISTS payments_provider_check,
    ADD CONSTRAINT payments_provider_check
        CHECK (provider IN ('paystack', 'monnify', 'opay', 'nomba'));

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO syntropy_app;
  END IF;
END $$;
