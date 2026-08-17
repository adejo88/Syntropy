-- Unique provider transaction id on payments (webhook_events already unique).
CREATE UNIQUE INDEX IF NOT EXISTS idx_payments_provider_tx
    ON payments (provider, provider_transaction_id)
    WHERE provider_transaction_id IS NOT NULL AND provider_transaction_id <> '';

-- Outbox lag /readyz reads status; dead is already allowed by CHECK.
