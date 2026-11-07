DROP FUNCTION IF EXISTS syntropy_platform_revoke_admin(uuid, uuid);
DROP FUNCTION IF EXISTS syntropy_platform_grant_admin(uuid, text);
DROP FUNCTION IF EXISTS syntropy_platform_consume_org_export(uuid, uuid, uuid);
DROP FUNCTION IF EXISTS syntropy_platform_store_org_export(uuid, uuid, bytea);
DROP FUNCTION IF EXISTS syntropy_platform_org_export_document(uuid);
DROP FUNCTION IF EXISTS syntropy_platform_audit(uuid, uuid, text, text, uuid, jsonb);

DROP TABLE IF EXISTS platform_org_exports;

CREATE OR REPLACE FUNCTION syntropy_platform_set_org_status(p_org uuid, p_status text, p_actor uuid)
RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
  IF current_setting('syntropy.platform_admin', true) IS DISTINCT FROM 'on' THEN
    RAISE EXCEPTION 'platform admin required' USING ERRCODE = '42501';
  END IF;
  IF p_status NOT IN ('active', 'suspended', 'deleted') THEN
    RAISE EXCEPTION 'invalid status' USING ERRCODE = '22023';
  END IF;
  UPDATE organizations SET status = p_status, updated_at = now() WHERE id = p_org;
  INSERT INTO audit_logs (org_id, actor_user_id, actor_type, action, entity_type, entity_id, metadata)
  VALUES (p_org, p_actor, 'user', 'platform.org_status', 'organization', p_org,
          jsonb_build_object('status', p_status));
END $$;
