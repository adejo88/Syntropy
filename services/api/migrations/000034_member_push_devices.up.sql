CREATE TABLE member_push_devices (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id       UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id      UUID NOT NULL,
    platform     TEXT NOT NULL CHECK (platform IN ('ios', 'android')),
    push_token   TEXT NOT NULL,
    app_version  TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (user_id, platform, push_token)
);
CREATE INDEX idx_member_push_devices_org ON member_push_devices(org_id);

CREATE TABLE router_presence (
    router_id    UUID PRIMARY KEY REFERENCES routers(id) ON DELETE CASCADE,
    presence     TEXT NOT NULL CHECK (presence IN ('online', 'offline')),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

ALTER TABLE outbox DROP CONSTRAINT IF EXISTS outbox_event_type_check;
ALTER TABLE outbox ADD CONSTRAINT outbox_event_type_check CHECK (event_type IN (
    'provision',
    'upgrade',
    'revoke',
    'coa_disconnect',
    'send_sms',
    'send_whatsapp',
    'send_telegram',
    'verify_and_fulfill',
    'router_push'
));
