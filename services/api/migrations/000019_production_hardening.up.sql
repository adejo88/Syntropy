-- Production hardening: webhook inbox, outbox verify_and_fulfill,
-- one paid entitlement per intent, onboarding complete token, grace default off.

CREATE TABLE IF NOT EXISTS webhook_events (
    id                       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id                   UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    provider                 TEXT NOT NULL,
    provider_reference       TEXT,
    provider_transaction_id  TEXT NOT NULL,
    amount_kobo              BIGINT,
    raw_event                JSONB,
    received_at              TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT webhook_events_provider_tx_unique UNIQUE (provider, provider_transaction_id)
);

CREATE INDEX IF NOT EXISTS idx_webhook_events_org
    ON webhook_events (org_id, received_at DESC);

ALTER TABLE outbox DROP CONSTRAINT IF EXISTS outbox_event_type_check;
ALTER TABLE outbox ADD CONSTRAINT outbox_event_type_check CHECK (event_type IN (
    'provision',
    'upgrade',
    'revoke',
    'coa_disconnect',
    'send_sms',
    'send_whatsapp',
    'send_telegram',
    'verify_and_fulfill'
));

ALTER TABLE outbox ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP;

CREATE UNIQUE INDEX IF NOT EXISTS idx_entitlements_one_active_payment
    ON entitlements (payment_intent_id)
    WHERE source = 'payment'
      AND payment_intent_id IS NOT NULL
      AND status NOT IN ('revoked', 'expired');

ALTER TABLE org_provision_jobs
    ADD COLUMN IF NOT EXISTS complete_token_hash BYTEA,
    ADD COLUMN IF NOT EXISTS completed_at TIMESTAMPTZ;

ALTER TABLE organizations
    ALTER COLUMN grace_policy SET DEFAULT '{
        "enabled": false,
        "max_duration_sec": 300,
        "grace_grants_per_mac_per_hour": 3,
        "grace_grants_per_ip_per_hour": 5,
        "grace_grants_per_phone_per_day": 10,
        "payment_intent_ttl_sec": 3600,
        "late_fulfill_days": 7,
        "grace_rate_limit": "256k/256k"
    }'::jsonb;

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON webhook_events TO syntropy_app;
  END IF;
END $$;
