ALTER TABLE users
    ADD COLUMN password_hash text NOT NULL DEFAULT '',
    ADD COLUMN totp_ciphertext bytea,
    ADD COLUMN totp_dek bytea,
    ADD COLUMN totp_key_id text,
    ADD COLUMN totp_key_version int,
    ADD COLUMN totp_enabled_at timestamptz,
    ADD COLUMN totp_last_step bigint;

ALTER TABLE users ALTER COLUMN password_hash DROP DEFAULT;

CREATE TABLE refresh_tokens (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    org_id          UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    token_hash      BYTEA NOT NULL UNIQUE,
    expires_at      TIMESTAMPTZ NOT NULL,
    revoked_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_refresh_tokens_user ON refresh_tokens(user_id)
    WHERE revoked_at IS NULL;

CREATE OR REPLACE FUNCTION syntropy_platform_lock_user(p_actor uuid, p_user uuid, p_reason text)
RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_status text;
    v_role text;
    v_revoked int;
BEGIN
    PERFORM syntropy_platform_guard();
    IF p_reason IS NULL OR length(btrim(p_reason)) NOT BETWEEN 3 AND 500 THEN
        RETURN 'invalid';
    END IF;
    IF p_actor = p_user THEN
        RETURN 'self';
    END IF;
    PERFORM pg_advisory_xact_lock(hashtext('syntropy_platform_admins'));
    SELECT status, CASE WHEN is_platform_admin THEN platform_role END INTO v_status, v_role
    FROM users WHERE id = p_user FOR UPDATE;
    IF NOT FOUND THEN
        RETURN 'not_found';
    END IF;
    IF v_status <> 'active' THEN
        RETURN 'not_active';
    END IF;
    IF v_role = 'superadmin' AND NOT EXISTS (
        SELECT 1 FROM users WHERE is_platform_admin AND platform_role = 'superadmin'
          AND status = 'active' AND id <> p_user) THEN
        RETURN 'last_superadmin';
    END IF;
    UPDATE users SET status = 'disabled', locked_at = now(), locked_reason = btrim(p_reason), locked_by = p_actor
    WHERE id = p_user;
    UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = p_user AND revoked_at IS NULL;
    GET DIAGNOSTICS v_revoked = ROW_COUNT;
    PERFORM syntropy_platform_audit(NULL, p_actor, 'platform.user_lock', 'user', p_user,
        jsonb_build_object('reason', btrim(p_reason), 'sessions_revoked', v_revoked));
    RETURN 'ok';
END $$;

CREATE OR REPLACE FUNCTION syntropy_platform_revoke_sessions(p_actor uuid, p_user uuid)
RETURNS int
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_revoked int;
BEGIN
    PERFORM syntropy_platform_guard();
    IF NOT EXISTS (SELECT 1 FROM users WHERE id = p_user) THEN
        RETURN -1;
    END IF;
    UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = p_user AND revoked_at IS NULL;
    GET DIAGNOSTICS v_revoked = ROW_COUNT;
    PERFORM syntropy_platform_audit(NULL, p_actor, 'platform.user_sessions_revoke', 'user', p_user,
        jsonb_build_object('sessions_revoked', v_revoked));
    RETURN v_revoked;
END $$;

CREATE OR REPLACE FUNCTION platform_list_admins()
RETURNS TABLE(user_id uuid, email text, display_name text, role text, status text,
              mfa_enrolled boolean, last_login_at timestamptz, created_at timestamptz)
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
    IF current_setting('syntropy.platform_admin', true) IS DISTINCT FROM 'on' THEN
        RAISE EXCEPTION 'platform admin required' USING ERRCODE = '42501';
    END IF;
    RETURN QUERY
    SELECT u.id, u.email::text, u.display_name::text, COALESCE(u.platform_role, 'support'), u.status::text,
           u.totp_enabled_at IS NOT NULL, u.last_login_at, u.created_at
    FROM users u WHERE u.is_platform_admin ORDER BY u.email;
END $$;

CREATE OR REPLACE FUNCTION syntropy_platform_reset_admin_mfa(p_actor uuid, p_user uuid)
RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_admin boolean;
    v_has_secret boolean;
BEGIN
    PERFORM syntropy_platform_guard();
    IF p_actor = p_user THEN
        RETURN 'self';
    END IF;
    SELECT is_platform_admin,
           (totp_ciphertext IS NOT NULL OR totp_enabled_at IS NOT NULL)
      INTO v_admin, v_has_secret
      FROM users WHERE id = p_user FOR UPDATE;
    IF NOT FOUND THEN
        RETURN 'not_found';
    END IF;
    IF NOT v_admin THEN
        RETURN 'not_admin';
    END IF;
    IF NOT v_has_secret THEN
        RETURN 'not_enrolled';
    END IF;
    UPDATE users
       SET totp_ciphertext = NULL, totp_dek = NULL, totp_key_id = NULL,
           totp_key_version = NULL, totp_enabled_at = NULL, totp_last_step = NULL
     WHERE id = p_user;
    PERFORM syntropy_platform_audit(NULL, p_actor, 'platform.mfa_reset', 'user', p_user, '{}'::jsonb);
    RETURN 'ok';
END $$;

CREATE OR REPLACE FUNCTION syntropy_purge_org(p_org uuid)
RETURNS jsonb
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    o organizations%ROWTYPE;
    keep text[] := ARRAY['organizations', 'audit_logs', 'audit_logs_archive', 'payments', 'webhook_events',
                         'wallet_ledger', 'customer_wallet_txns', 'expense_ledger', 'platform_invoices',
                         'platform_webhook_events', 'platform_emails'];
    pending text[];
    still text[];
    t text;
    n bigint;
    deleted jsonb := '{}'::jsonb;
    progress boolean;
    v_users uuid[];
BEGIN
    IF p_org = '506a3ec4-2337-492c-9897-8a0d213bace8'::uuid THEN
        RETURN jsonb_build_object('outcome', 'protected');
    END IF;
    SELECT * INTO o FROM organizations WHERE id = p_org FOR UPDATE;
    IF NOT FOUND THEN
        RETURN jsonb_build_object('outcome', 'not_found');
    END IF;
    IF o.purged_at IS NOT NULL THEN
        RETURN jsonb_build_object('outcome', 'already_purged');
    END IF;
    IF o.status <> 'deleted' OR o.deleted_at IS NULL OR o.deleted_at >= now() - interval '30 days' THEN
        RETURN jsonb_build_object('outcome', 'not_due');
    END IF;

    SELECT array_agg(m.user_id) INTO v_users FROM org_members m JOIN users u ON u.id = m.user_id
    WHERE m.org_id = p_org AND NOT u.is_platform_admin
      AND NOT EXISTS (SELECT 1 FROM org_members x WHERE x.user_id = m.user_id AND x.org_id <> p_org);

    SELECT array_agg(c.table_name::text ORDER BY c.table_name) INTO pending
    FROM information_schema.columns c
    JOIN information_schema.tables tb ON tb.table_schema = c.table_schema AND tb.table_name = c.table_name
    WHERE c.table_schema = 'public' AND c.column_name = 'org_id' AND tb.table_type = 'BASE TABLE'
      AND c.table_name::text <> ALL (keep) AND c.table_name::text NOT LIKE 'finance\_%';

    LOOP
        progress := false;
        still := ARRAY[]::text[];
        FOREACH t IN ARRAY COALESCE(pending, ARRAY[]::text[]) LOOP
            BEGIN
                EXECUTE format('DELETE FROM %I WHERE org_id = $1', t) USING p_org;
                GET DIAGNOSTICS n = ROW_COUNT;
                deleted := deleted || jsonb_build_object(t, n);
                progress := true;
            EXCEPTION WHEN foreign_key_violation THEN
                still := still || t;
            END;
        END LOOP;
        pending := still;
        EXIT WHEN NOT progress OR cardinality(pending) = 0;
    END LOOP;

    UPDATE customers SET phone = 'purged-' || id::text, name = NULL, email = NULL, notes = NULL WHERE org_id = p_org;
    UPDATE customer_accounts SET phone = NULL, password_hash = '!purged' WHERE org_id = p_org;
    UPDATE users SET email = 'purged-' || id::text || '@purged.invalid', display_name = NULL,
                     password_hash = '!purged', status = 'disabled', setup_token_hash = NULL,
                     setup_token_expires_at = NULL, totp_ciphertext = NULL, totp_dek = NULL,
                     totp_key_id = NULL, totp_key_version = NULL, totp_enabled_at = NULL
    WHERE id = ANY (COALESCE(v_users, ARRAY[]::uuid[]));
    UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = ANY (COALESCE(v_users, ARRAY[]::uuid[])) AND revoked_at IS NULL;

    UPDATE organizations SET purged_at = now(), updated_at = now() WHERE id = p_org;
    INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
    VALUES (p_org, NULL, 'system', 'platform.org_purge', 'organization', p_org,
            jsonb_build_object('deleted_rows', deleted, 'retained_tables', to_jsonb(COALESCE(pending, ARRAY[]::text[])),
                               'users_anonymized', COALESCE(cardinality(v_users), 0), 'deleted_at', o.deleted_at));
    RETURN jsonb_build_object('outcome', 'purged', 'deleted_rows', deleted, 'retained_tables', to_jsonb(pending));
END $$;

DROP TABLE support_grants;
