ALTER TABLE organizations
    ALTER COLUMN grace_policy SET DEFAULT '{
        "enabled": true,
        "max_duration_sec": 300,
        "grace_grants_per_mac_per_hour": 3,
        "grace_grants_per_ip_per_hour": 5,
        "grace_grants_per_phone_per_day": 10,
        "payment_intent_ttl_sec": 3600,
        "late_fulfill_days": 7
    }'::jsonb;

ALTER TABLE org_provision_jobs
    DROP COLUMN IF EXISTS complete_token_hash,
    DROP COLUMN IF EXISTS completed_at;

DROP INDEX IF EXISTS idx_entitlements_one_active_payment;

ALTER TABLE outbox DROP COLUMN IF EXISTS updated_at;

ALTER TABLE outbox DROP CONSTRAINT IF EXISTS outbox_event_type_check;
ALTER TABLE outbox ADD CONSTRAINT outbox_event_type_check CHECK (event_type IN (
    'provision',
    'upgrade',
    'revoke',
    'coa_disconnect',
    'send_sms',
    'send_whatsapp',
    'send_telegram'
));

DROP TABLE IF EXISTS webhook_events;
