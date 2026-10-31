-- Platform org export blobs. The payload is bytea in the database.
-- The API does not write a file. syntropy_app can see a row only when
-- syntropy.platform_admin is on. Writes go through definers that check
-- the same GUC. The worker (BYPASSRLS) deletes rows older than 24 hours.
-- Not FORCE ROW LEVEL SECURITY.

CREATE TABLE platform_org_exports (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id        UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    requested_by  UUID REFERENCES users(id) ON DELETE SET NULL,
    payload       BYTEA NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_platform_org_exports_org_created
    ON platform_org_exports (org_id, created_at DESC);
CREATE INDEX idx_platform_org_exports_created
    ON platform_org_exports (created_at);

ALTER TABLE platform_org_exports ENABLE ROW LEVEL SECURITY;
CREATE POLICY syntropy_platform_admin ON platform_org_exports
    TO syntropy_app
    USING (current_setting('syntropy.platform_admin', true) = 'on')
    WITH CHECK (current_setting('syntropy.platform_admin', true) = 'on');

-- Suspend, restore, and delete. Audit action follows the status.
-- Open entitlements get a coa_disconnect outbox row on suspend only.
-- radcheck is not touched. The production org cannot leave active.
CREATE OR REPLACE FUNCTION syntropy_platform_set_org_status(p_org uuid, p_status text, p_actor uuid)
RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_action text;
BEGIN
    IF current_setting('syntropy.platform_admin', true) IS DISTINCT FROM 'on' THEN
        RAISE EXCEPTION 'platform admin required' USING ERRCODE = '42501';
    END IF;
    IF p_status NOT IN ('active', 'suspended', 'deleted') THEN
        RAISE EXCEPTION 'invalid status' USING ERRCODE = '22023';
    END IF;
    IF p_org = '506a3ec4-2337-492c-9897-8a0d213bace8'::uuid AND p_status IS DISTINCT FROM 'active' THEN
        RAISE EXCEPTION 'live org protected' USING ERRCODE = 'P0001';
    END IF;
    UPDATE organizations SET status = p_status, updated_at = now() WHERE id = p_org;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'org not found' USING ERRCODE = 'P0002';
    END IF;
    v_action := CASE p_status
        WHEN 'suspended' THEN 'platform.org_suspend'
        WHEN 'active' THEN 'platform.org_restore'
        WHEN 'deleted' THEN 'platform.org_delete'
        ELSE 'platform.org_status'
    END;
    IF p_status = 'suspended' THEN
        INSERT INTO outbox (org_id, aggregate_type, aggregate_id, event_type, payload)
        SELECT e.org_id, 'entitlement', e.id, 'coa_disconnect',
               jsonb_build_object('entitlement_id', e.id, 'reason', 'org_suspended')
        FROM entitlements e
        WHERE e.org_id = p_org AND e.status IN ('active', 'grace');
    END IF;
    INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
    VALUES (p_org, p_actor, 'user', v_action, 'organization', p_org,
            jsonb_build_object('status', p_status));
END $$;

CREATE OR REPLACE FUNCTION syntropy_platform_audit(
    p_org uuid,
    p_actor uuid,
    p_action text,
    p_entity_type text,
    p_entity_id uuid,
    p_metadata jsonb
) RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
    IF current_setting('syntropy.platform_admin', true) IS DISTINCT FROM 'on' THEN
        RAISE EXCEPTION 'platform admin required' USING ERRCODE = '42501';
    END IF;
    INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
    VALUES (p_org, p_actor, 'user', p_action, p_entity_type, p_entity_id, COALESCE(p_metadata, '{}'::jsonb));
END $$;

CREATE OR REPLACE FUNCTION syntropy_platform_org_export_document(p_org uuid)
RETURNS jsonb
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    doc jsonb := '{}'::jsonb;
    part jsonb;
    cols text;
    q text;
    rec record;
BEGIN
    IF current_setting('syntropy.platform_admin', true) IS DISTINCT FROM 'on' THEN
        RAISE EXCEPTION 'platform admin required' USING ERRCODE = '42501';
    END IF;
    IF p_org = '506a3ec4-2337-492c-9897-8a0d213bace8'::uuid THEN
        RAISE EXCEPTION 'live org protected' USING ERRCODE = 'P0001';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM organizations o WHERE o.id = p_org) THEN
        RETURN NULL;
    END IF;

    FOR rec IN
        SELECT v.table_name, v.pred
        FROM (
            SELECT c.table_name::text AS table_name, 'org_id = $1'::text AS pred
            FROM information_schema.columns c
            JOIN information_schema.tables tb
              ON tb.table_schema = c.table_schema AND tb.table_name = c.table_name
            WHERE c.table_schema = 'public'
              AND c.column_name = 'org_id'
              AND tb.table_type = 'BASE TABLE'
              AND c.table_name <> 'platform_org_exports'
            UNION ALL
            SELECT 'organizations', 'id = $1'
            UNION ALL
            SELECT 'users', 'id IN (SELECT m.user_id FROM org_members m WHERE m.org_id = $1)'
            UNION ALL
            SELECT 'session_bindings', 'entitlement_id IN (SELECT e.id FROM entitlements e WHERE e.org_id = $1)'
            UNION ALL
            SELECT 'router_presence', 'router_id IN (SELECT r.id FROM routers r WHERE r.org_id = $1)'
            UNION ALL
            SELECT 'entitlement_outage_credits', 'entitlement_id IN (SELECT e.id FROM entitlements e WHERE e.org_id = $1)'
        ) v
        WHERE to_regclass('public.' || v.table_name) IS NOT NULL
        ORDER BY v.table_name
    LOOP
        SELECT string_agg(format('%I', column_name), ', ' ORDER BY ordinal_position)
        INTO cols
        FROM information_schema.columns
        WHERE table_schema = 'public'
          AND table_name = rec.table_name
          AND column_name NOT LIKE '%\_ciphertext' ESCAPE '\'
          AND column_name NOT LIKE '%\_dek_wrapped' ESCAPE '\'
          AND column_name NOT LIKE 'radius_secret\_%' ESCAPE '\'
          AND column_name <> 'password_hash'
          AND column_name <> 'token_hash'
          AND column_name NOT LIKE '%\_token_hash' ESCAPE '\'
          AND column_name <> 'rate_limit_key'
          AND column_name <> 'secret';
        IF cols IS NULL THEN
            CONTINUE;
        END IF;
        q := format(
            'SELECT COALESCE(jsonb_agg(to_jsonb(s)), ''[]''::jsonb) FROM (SELECT %s FROM public.%I WHERE %s) s',
            cols, rec.table_name, rec.pred
        );
        EXECUTE q INTO part USING p_org;
        doc := doc || jsonb_build_object(rec.table_name, part);
    END LOOP;
    RETURN doc;
END $$;

CREATE OR REPLACE FUNCTION syntropy_platform_store_org_export(p_org uuid, p_actor uuid, p_payload bytea)
RETURNS uuid
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_id uuid;
BEGIN
    IF current_setting('syntropy.platform_admin', true) IS DISTINCT FROM 'on' THEN
        RAISE EXCEPTION 'platform admin required' USING ERRCODE = '42501';
    END IF;
    IF p_org = '506a3ec4-2337-492c-9897-8a0d213bace8'::uuid THEN
        RAISE EXCEPTION 'live org protected' USING ERRCODE = 'P0001';
    END IF;
    IF p_payload IS NULL OR octet_length(p_payload) = 0 THEN
        RAISE EXCEPTION 'empty export' USING ERRCODE = '22023';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM organizations o WHERE o.id = p_org) THEN
        RAISE EXCEPTION 'org not found' USING ERRCODE = 'P0002';
    END IF;
    INSERT INTO platform_org_exports (org_id, requested_by, payload)
    VALUES (p_org, p_actor, p_payload)
    RETURNING id INTO v_id;
    INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
    VALUES (p_org, p_actor, 'user', 'platform.org_export', 'organization', p_org,
            jsonb_build_object('export_id', v_id));
    RETURN v_id;
END $$;

CREATE OR REPLACE FUNCTION syntropy_platform_consume_org_export(p_org uuid, p_export uuid, p_actor uuid)
RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_id uuid;
BEGIN
    IF current_setting('syntropy.platform_admin', true) IS DISTINCT FROM 'on' THEN
        RAISE EXCEPTION 'platform admin required' USING ERRCODE = '42501';
    END IF;
    DELETE FROM platform_org_exports
    WHERE id = p_export AND org_id = p_org
    RETURNING id INTO v_id;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'export not found' USING ERRCODE = 'P0002';
    END IF;
    INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
    VALUES (p_org, p_actor, 'user', 'platform.org_export_download', 'platform_org_export', v_id,
            jsonb_build_object('export_id', v_id));
END $$;

CREATE OR REPLACE FUNCTION syntropy_platform_grant_admin(p_actor uuid, p_email text)
RETURNS TABLE(user_id uuid, outcome text)
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_id uuid;
    v_status text;
BEGIN
    IF current_setting('syntropy.platform_admin', true) IS DISTINCT FROM 'on' THEN
        RAISE EXCEPTION 'platform admin required' USING ERRCODE = '42501';
    END IF;
    SELECT u.id, u.status INTO v_id, v_status FROM users u WHERE u.email = p_email;
    IF NOT FOUND THEN
        user_id := NULL;
        outcome := 'not_found';
        RETURN NEXT;
        RETURN;
    END IF;
    user_id := v_id;
    IF v_status IS DISTINCT FROM 'active' THEN
        outcome := 'not_active';
        RETURN NEXT;
        RETURN;
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM org_members m
        WHERE m.user_id = v_id AND m.status = 'active'
    ) THEN
        outcome := 'no_membership';
        RETURN NEXT;
        RETURN;
    END IF;
    UPDATE users
    SET is_platform_admin = TRUE, updated_at = now()
    WHERE id = v_id AND NOT is_platform_admin;
    IF FOUND THEN
        INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
        VALUES (NULL, p_actor, 'user', 'platform.admin_grant', 'user', v_id,
                jsonb_build_object('email', p_email));
    END IF;
    outcome := 'ok';
    RETURN NEXT;
END $$;

CREATE OR REPLACE FUNCTION syntropy_platform_revoke_admin(p_actor uuid, p_user uuid)
RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_flag boolean;
    v_count int;
BEGIN
    IF current_setting('syntropy.platform_admin', true) IS DISTINCT FROM 'on' THEN
        RAISE EXCEPTION 'platform admin required' USING ERRCODE = '42501';
    END IF;
    PERFORM pg_advisory_xact_lock(4213);
    SELECT is_platform_admin INTO v_flag FROM users WHERE id = p_user;
    IF NOT FOUND THEN
        RETURN 'not_found';
    END IF;
    IF NOT v_flag THEN
        RETURN 'not_admin';
    END IF;
    SELECT count(*) INTO v_count FROM users WHERE is_platform_admin;
    IF v_count <= 1 THEN
        RETURN 'last_admin';
    END IF;
    UPDATE users SET is_platform_admin = FALSE, updated_at = now() WHERE id = p_user AND is_platform_admin;
    INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
    VALUES (NULL, p_actor, 'user', 'platform.admin_revoke', 'user', p_user, '{}'::jsonb);
    RETURN 'ok';
END $$;

REVOKE ALL ON FUNCTION syntropy_platform_set_org_status(uuid, text, uuid) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_platform_audit(uuid, uuid, text, text, uuid, jsonb) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_platform_org_export_document(uuid) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_platform_store_org_export(uuid, uuid, bytea) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_platform_consume_org_export(uuid, uuid, uuid) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_platform_grant_admin(uuid, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_platform_revoke_admin(uuid, uuid) FROM PUBLIC;

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
        GRANT EXECUTE ON FUNCTION syntropy_platform_set_org_status(uuid, text, uuid) TO syntropy_app;
        GRANT EXECUTE ON FUNCTION syntropy_platform_audit(uuid, uuid, text, text, uuid, jsonb) TO syntropy_app;
        GRANT EXECUTE ON FUNCTION syntropy_platform_org_export_document(uuid) TO syntropy_app;
        GRANT EXECUTE ON FUNCTION syntropy_platform_store_org_export(uuid, uuid, bytea) TO syntropy_app;
        GRANT EXECUTE ON FUNCTION syntropy_platform_consume_org_export(uuid, uuid, uuid) TO syntropy_app;
        GRANT EXECUTE ON FUNCTION syntropy_platform_grant_admin(uuid, text) TO syntropy_app;
        GRANT EXECUTE ON FUNCTION syntropy_platform_revoke_admin(uuid, uuid) TO syntropy_app;
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_worker') THEN
        GRANT SELECT, DELETE ON platform_org_exports TO syntropy_worker;
    END IF;
END $$;
