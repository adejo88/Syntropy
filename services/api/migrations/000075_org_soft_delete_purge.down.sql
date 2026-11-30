DROP FUNCTION IF EXISTS syntropy_purge_due_orgs(int);
DROP FUNCTION IF EXISTS syntropy_purge_org(uuid);
DROP FUNCTION IF EXISTS platform_org_lifecycle();
DROP FUNCTION IF EXISTS syntropy_platform_undelete_org(uuid, uuid, text);
-- Restore the 000059 set_org_status.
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
ALTER TABLE organizations
    DROP COLUMN IF EXISTS purged_at,
    DROP COLUMN IF EXISTS status_before_delete,
    DROP COLUMN IF EXISTS deleted_at;
