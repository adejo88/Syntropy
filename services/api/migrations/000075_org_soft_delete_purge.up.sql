-- FR-72/76: delete is a soft delete with a 30-day restore window. After 30
-- days syntropy_worker purges tenant data, keeps a tombstone organizations row,
-- the audit history and the immutable money records (payments, ledgers,
-- finance_*), and scrubs personal data from rows those records still need.
ALTER TABLE organizations
    ADD COLUMN IF NOT EXISTS deleted_at           timestamptz,
    ADD COLUMN IF NOT EXISTS status_before_delete text,
    ADD COLUMN IF NOT EXISTS purged_at            timestamptz;

-- Orgs already deleted before this migration start their window now.
UPDATE organizations SET deleted_at = now(), status_before_delete = 'active'
WHERE status = 'deleted' AND deleted_at IS NULL;

CREATE OR REPLACE FUNCTION syntropy_platform_set_org_status(p_org uuid, p_status text, p_actor uuid)
RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_action text;
    v_old text;
    v_purged timestamptz;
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
    SELECT status, purged_at INTO v_old, v_purged FROM organizations WHERE id = p_org FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'org not found' USING ERRCODE = 'P0002';
    END IF;
    IF v_purged IS NOT NULL THEN
        RAISE EXCEPTION 'org purged' USING ERRCODE = 'P0001';
    END IF;
    -- A deleted org comes back only through syntropy_platform_undelete_org.
    IF v_old = 'deleted' THEN
        RAISE EXCEPTION 'org deleted: use undelete' USING ERRCODE = 'P0001';
    END IF;
    IF p_status = 'deleted' THEN
        UPDATE organizations SET status = 'deleted', deleted_at = now(), status_before_delete = v_old, updated_at = now()
        WHERE id = p_org;
    ELSE
        UPDATE organizations SET status = p_status, updated_at = now() WHERE id = p_org;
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
    IF p_status = 'deleted' THEN
        INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
        VALUES (p_org, p_actor, 'user', 'platform.org_purge_scheduled', 'organization', p_org,
                jsonb_build_object('purge_after', now() + interval '30 days', 'previous_status', v_old));
    END IF;
END $$;

CREATE OR REPLACE FUNCTION syntropy_platform_undelete_org(p_actor uuid, p_org uuid, p_confirm_name text)
RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    o organizations%ROWTYPE;
    v_to text;
BEGIN
    PERFORM syntropy_platform_guard();
    SELECT * INTO o FROM organizations WHERE id = p_org FOR UPDATE;
    IF NOT FOUND THEN
        RETURN 'not_found';
    END IF;
    IF o.purged_at IS NOT NULL THEN
        RETURN 'purged';
    END IF;
    IF o.status <> 'deleted' THEN
        RETURN 'not_deleted';
    END IF;
    IF o.name IS DISTINCT FROM p_confirm_name THEN
        RETURN 'name_mismatch';
    END IF;
    IF o.deleted_at < now() - interval '30 days' THEN
        RETURN 'expired';
    END IF;
    v_to := CASE WHEN o.status_before_delete = 'suspended' THEN 'suspended' ELSE 'active' END;
    UPDATE organizations SET status = v_to, deleted_at = NULL, status_before_delete = NULL, updated_at = now()
    WHERE id = p_org;
    PERFORM syntropy_platform_audit(p_org, p_actor, 'platform.org_undelete', 'organization', p_org,
        jsonb_build_object('restored_status', v_to, 'deleted_at', o.deleted_at));
    RETURN 'ok';
END $$;

-- Lifecycle columns for the directory (days left before purge).
CREATE OR REPLACE FUNCTION platform_org_lifecycle()
RETURNS TABLE(id uuid, deleted_at timestamptz, purged_at timestamptz)
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
    PERFORM syntropy_platform_guard();
    RETURN QUERY SELECT o.id, o.deleted_at, o.purged_at FROM organizations o;
END $$;

-- FR-76: one org per call (one transaction), only deleted for 30+ days,
-- never the protected org, idempotent (purged_at set once).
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

    -- Members who belong to no other org are anonymized after their rows go.
    SELECT array_agg(m.user_id) INTO v_users FROM org_members m JOIN users u ON u.id = m.user_id
    WHERE m.org_id = p_org AND NOT u.is_platform_admin
      AND NOT EXISTS (SELECT 1 FROM org_members x WHERE x.user_id = m.user_id AND x.org_id <> p_org);

    SELECT array_agg(c.table_name::text ORDER BY c.table_name) INTO pending
    FROM information_schema.columns c
    JOIN information_schema.tables tb ON tb.table_schema = c.table_schema AND tb.table_name = c.table_name
    WHERE c.table_schema = 'public' AND c.column_name = 'org_id' AND tb.table_type = 'BASE TABLE'
      AND c.table_name::text <> ALL (keep) AND c.table_name::text NOT LIKE 'finance\_%';

    -- Delete in passes; a table still referenced by a kept row keeps those
    -- rows (foreign key) and is scrubbed below instead.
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

-- The worker picks due orgs; one call each.
CREATE OR REPLACE FUNCTION syntropy_purge_due_orgs(p_limit int)
RETURNS SETOF uuid
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT id FROM organizations
    WHERE status = 'deleted' AND purged_at IS NULL AND deleted_at < now() - interval '30 days'
      AND id <> '506a3ec4-2337-492c-9897-8a0d213bace8'::uuid
    ORDER BY deleted_at LIMIT LEAST(GREATEST(p_limit, 1), 100);
$$;

REVOKE ALL ON FUNCTION syntropy_platform_undelete_org(uuid, uuid, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION platform_org_lifecycle() FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_purge_org(uuid) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_purge_due_orgs(int) FROM PUBLIC;
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
        GRANT EXECUTE ON FUNCTION syntropy_platform_undelete_org(uuid, uuid, text) TO syntropy_app;
        GRANT EXECUTE ON FUNCTION platform_org_lifecycle() TO syntropy_app;
    END IF;
    -- Purge is system-only: the api role cannot call it.
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_worker') THEN
        GRANT EXECUTE ON FUNCTION syntropy_purge_org(uuid) TO syntropy_worker;
        GRANT EXECUTE ON FUNCTION syntropy_purge_due_orgs(int) TO syntropy_worker;
    END IF;
END $$;
