-- Phase 2: notifications, grace grants, restore tokens

CREATE TABLE IF NOT EXISTS notification_logs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    channel         TEXT NOT NULL
                    CHECK (channel IN ('sms_termii', 'whatsapp', 'telegram')),
    recipient       TEXT NOT NULL,
    event_type      TEXT NOT NULL
                    CHECK (event_type IN (
                        'payment_receipt',
                        'expiry_warning',
                        'voucher_delivery',
                        'admin_alert',
                        'restore_link',
                        'otp'
                    )),
    status          TEXT NOT NULL
                    CHECK (status IN ('queued', 'sent', 'failed', 'delivered')),
    provider_ref    TEXT,
    error_message   TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_notification_logs_org ON notification_logs(org_id, created_at DESC);

CREATE TABLE IF NOT EXISTS grace_grants (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id          UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    intent_id       UUID NOT NULL REFERENCES payment_intents(id) ON DELETE CASCADE,
    mac_address     MACADDR,
    client_ip       INET,
    phone           TEXT,
    granted_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at      TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_grace_grants_org_time ON grace_grants(org_id, granted_at DESC);
CREATE INDEX idx_grace_grants_intent ON grace_grants(intent_id);

CREATE TABLE IF NOT EXISTS portal_rate_counters (
    id              BIGSERIAL PRIMARY KEY,
    org_id          UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    counter_key     TEXT NOT NULL,
    window_start    TIMESTAMPTZ NOT NULL,
    count           INT NOT NULL DEFAULT 0,
    UNIQUE (org_id, counter_key, window_start)
);

-- Ensure entitlements can store restore token hash (column may already exist from phase1)
-- Phase1 entitlements already has restore_token_hash BYTEA

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO syntropy_app;
    GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO syntropy_app;
  END IF;
END $$;
