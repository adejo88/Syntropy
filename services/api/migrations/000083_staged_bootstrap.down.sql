ALTER TABLE outbox DROP CONSTRAINT IF EXISTS outbox_event_type_check;
ALTER TABLE outbox ADD CONSTRAINT outbox_event_type_check
    CHECK ((event_type = ANY (ARRAY['provision'::text, 'upgrade'::text, 'revoke'::text,
        'coa_disconnect'::text, 'send_sms'::text, 'send_whatsapp'::text, 'send_telegram'::text,
        'verify_and_fulfill'::text, 'router_push'::text, 'router_hardening'::text])));

DROP FUNCTION IF EXISTS syntropy_bootstrap_confirm(bytea);
DROP FUNCTION IF EXISTS syntropy_bootstrap_artifact_by_hash(bytea);

DROP INDEX IF EXISTS router_bootstrap_artifacts_confirm_hash_uidx;
DROP INDEX IF EXISTS router_bootstrap_artifacts_token_hash_uidx;
DROP INDEX IF EXISTS idx_routers_provision_status;

ALTER TABLE router_bootstrap_artifacts
    DROP COLUMN IF EXISTS confirm_token_hash,
    DROP COLUMN IF EXISTS token_hash;

ALTER TABLE routers DROP CONSTRAINT IF EXISTS routers_provision_status_check;
ALTER TABLE routers
    DROP COLUMN IF EXISTS stage2_spec,
    DROP COLUMN IF EXISTS stage2_cursor,
    DROP COLUMN IF EXISTS provision_status;
