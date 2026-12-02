-- radius_site_nas_refresh rewrites a site's NAS-Identifier check rows when a
-- router joins or leaves the site (site-scoped voucher roaming).
ALTER TABLE outbox DROP CONSTRAINT IF EXISTS outbox_event_type_check;
ALTER TABLE outbox ADD CONSTRAINT outbox_event_type_check
    CHECK ((event_type = ANY (ARRAY['provision'::text, 'upgrade'::text, 'revoke'::text,
        'coa_disconnect'::text, 'send_sms'::text, 'send_whatsapp'::text, 'send_telegram'::text,
        'verify_and_fulfill'::text, 'router_push'::text, 'router_hardening'::text,
        'router_stage2'::text, 'radius_site_nas_refresh'::text])));
