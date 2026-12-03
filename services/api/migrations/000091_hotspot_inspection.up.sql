-- Read-only hotspot inspection evidence for support and captive-path diagnosis.
ALTER TABLE router_health ADD COLUMN IF NOT EXISTS inspection text;

ALTER TABLE outbox DROP CONSTRAINT IF EXISTS outbox_event_type_check;
ALTER TABLE outbox ADD CONSTRAINT outbox_event_type_check
    CHECK ((event_type = ANY (ARRAY['provision'::text, 'upgrade'::text, 'revoke'::text,
        'coa_disconnect'::text, 'send_sms'::text, 'send_whatsapp'::text, 'send_telegram'::text,
        'verify_and_fulfill'::text, 'router_push'::text, 'router_hardening'::text,
        'router_stage2'::text, 'radius_site_nas_refresh'::text, 'router_inspect'::text])));
