-- Staged one-paste bootstrap (C1–C4 / H1–H3): operator-facing provision
-- status, hashed bootstrap + confirm tokens, and a resumable stage-2 cursor.
-- Does not rewrite existing routers; legacy path_token rows stay valid.

ALTER TABLE routers
    ADD COLUMN IF NOT EXISTS provision_status text,
    ADD COLUMN IF NOT EXISTS stage2_cursor integer NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS stage2_spec jsonb;

ALTER TABLE routers DROP CONSTRAINT IF EXISTS routers_provision_status_check;
ALTER TABLE routers
    ADD CONSTRAINT routers_provision_status_check
    CHECK (provision_status IS NULL OR provision_status = ANY (ARRAY[
        'pending_paste'::text,
        'connected'::text,
        'configuring'::text,
        'ready'::text,
        'failed'::text
    ]));

CREATE INDEX IF NOT EXISTS idx_routers_provision_status
    ON routers (provision_status)
    WHERE provision_status IS NOT NULL;

ALTER TABLE router_bootstrap_artifacts
    ALTER COLUMN path_token DROP NOT NULL;
ALTER TABLE router_bootstrap_artifacts
    ADD COLUMN IF NOT EXISTS token_hash bytea,
    ADD COLUMN IF NOT EXISTS confirm_token_hash bytea;

-- Unique among live (non-revoked) hashed tokens. Legacy path_token rows have
-- a NULL hash and are unaffected.
CREATE UNIQUE INDEX IF NOT EXISTS router_bootstrap_artifacts_token_hash_uidx
    ON router_bootstrap_artifacts (token_hash)
    WHERE token_hash IS NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS router_bootstrap_artifacts_confirm_hash_uidx
    ON router_bootstrap_artifacts (confirm_token_hash)
    WHERE confirm_token_hash IS NOT NULL;

-- Public download lookup by SHA-256 of the presented token. SECURITY DEFINER
-- matches syntropy_bootstrap_artifact so the app role does not need a
-- cross-org SELECT on the table (RLS).
CREATE OR REPLACE FUNCTION syntropy_bootstrap_artifact_by_hash(p_hash bytea)
RETURNS TABLE (
  id uuid,
  org_id uuid,
  rsc_body text,
  rsc_body_ciphertext bytea,
  rsc_body_dek_wrapped bytea,
  rsc_body_kms_key_id text,
  rsc_body_key_version int,
  expires_at timestamptz,
  max_downloads int,
  download_count int,
  revoked_at timestamptz,
  portal_slug text,
  router_id uuid
)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
  SELECT a.id, a.org_id, a.rsc_body, a.rsc_body_ciphertext, a.rsc_body_dek_wrapped,
         a.rsc_body_kms_key_id, a.rsc_body_key_version,
         a.expires_at, a.max_downloads, a.download_count, a.revoked_at, r.portal_slug,
         a.router_id
  FROM router_bootstrap_artifacts a
  JOIN routers r ON r.id = a.router_id
  WHERE a.token_hash = p_hash
  LIMIT 1;
$$;

CREATE OR REPLACE FUNCTION syntropy_bootstrap_confirm(p_hash bytea)
RETURNS TABLE (
  id uuid,
  org_id uuid,
  router_id uuid,
  expires_at timestamptz,
  revoked_at timestamptz,
  provision_status text,
  last_handshake_at timestamptz,
  status text,
  wg_public_key text
)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
  SELECT a.id, a.org_id, a.router_id, a.expires_at, a.revoked_at,
         r.provision_status, r.last_handshake_at, r.status, r.wg_public_key
  FROM router_bootstrap_artifacts a
  JOIN routers r ON r.id = a.router_id
  WHERE a.confirm_token_hash = p_hash
  LIMIT 1;
$$;

REVOKE ALL ON FUNCTION syntropy_bootstrap_artifact_by_hash(bytea) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_bootstrap_confirm(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION syntropy_bootstrap_artifact_by_hash(bytea) TO syntropy_app;
GRANT EXECUTE ON FUNCTION syntropy_bootstrap_confirm(bytea) TO syntropy_app;

-- Allow the stage-2 outbox event. Keep every previously allowed type.
ALTER TABLE outbox DROP CONSTRAINT IF EXISTS outbox_event_type_check;
ALTER TABLE outbox ADD CONSTRAINT outbox_event_type_check
    CHECK ((event_type = ANY (ARRAY['provision'::text, 'upgrade'::text, 'revoke'::text,
        'coa_disconnect'::text, 'send_sms'::text, 'send_whatsapp'::text, 'send_telegram'::text,
        'verify_and_fulfill'::text, 'router_push'::text, 'router_hardening'::text,
        'router_stage2'::text])));
