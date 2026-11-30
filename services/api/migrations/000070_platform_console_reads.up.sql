-- Platform console Phase 1 (PRD v2.1.0): platform roles and cross-tenant
-- read definers. Every definer returns nothing (or raises) unless the
-- syntropy.platform_admin GUC is on, which the API sets only on /v1/platform/*.
-- Columns are explicit: no router credential, RADIUS secret, WireGuard key,
-- Paystack code, password hash, or token hash leaves these functions.

-- Roles. NULL for non-admins. Existing admins become superadmin.
ALTER TABLE users ADD COLUMN platform_role text
    CHECK (platform_role IS NULL OR platform_role IN ('superadmin', 'support'));
UPDATE users SET platform_role = 'superadmin' WHERE is_platform_admin AND platform_role IS NULL;
ALTER TABLE users ADD COLUMN last_login_at timestamptz;

-- Keep the flag and the role consistent. A grant without a role is support
-- (least privilege) unless no superadmin exists yet (first seed admin).
CREATE OR REPLACE FUNCTION syntropy_platform_role_sync() RETURNS trigger
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
    IF NOT NEW.is_platform_admin THEN
        NEW.platform_role := NULL;
    ELSIF NEW.platform_role IS NULL THEN
        IF EXISTS (SELECT 1 FROM users u WHERE u.id <> NEW.id AND u.is_platform_admin AND u.platform_role = 'superadmin') THEN
            NEW.platform_role := 'support';
        ELSE
            NEW.platform_role := 'superadmin';
        END IF;
    END IF;
    RETURN NEW;
END $$;

CREATE TRIGGER users_platform_role_sync
    BEFORE INSERT OR UPDATE OF is_platform_admin, platform_role ON users
    FOR EACH ROW EXECUTE FUNCTION syntropy_platform_role_sync();

-- Live role lookup for the middleware. Not gated on the GUC: it is the check
-- that decides the GUC. Returns NULL for a non-admin or disabled user.
CREATE OR REPLACE FUNCTION syntropy_platform_live_role(p_user uuid)
RETURNS text
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT CASE WHEN u.is_platform_admin AND u.status = 'active'
                THEN COALESCE(u.platform_role, 'support') END
    FROM users u WHERE u.id = p_user
$$;

-- Role change. The last superadmin cannot be demoted.
CREATE OR REPLACE FUNCTION syntropy_platform_set_role(p_actor uuid, p_user uuid, p_role text)
RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_old text;
BEGIN
    IF current_setting('syntropy.platform_admin', true) IS DISTINCT FROM 'on' THEN
        RAISE EXCEPTION 'platform admin required' USING ERRCODE = '42501';
    END IF;
    IF p_role NOT IN ('superadmin', 'support') THEN
        RAISE EXCEPTION 'invalid role' USING ERRCODE = '22023';
    END IF;
    PERFORM pg_advisory_xact_lock(hashtext('syntropy_platform_admins'));
    SELECT platform_role INTO v_old FROM users WHERE id = p_user AND is_platform_admin FOR UPDATE;
    IF NOT FOUND THEN
        RETURN 'not_admin';
    END IF;
    IF v_old = p_role THEN
        RETURN 'ok';
    END IF;
    IF v_old = 'superadmin' AND (SELECT count(*) FROM users WHERE is_platform_admin AND platform_role = 'superadmin' AND status = 'active') <= 1 THEN
        RETURN 'last_superadmin';
    END IF;
    UPDATE users SET platform_role = p_role, updated_at = now() WHERE id = p_user;
    PERFORM syntropy_platform_audit(NULL, p_actor, 'platform.admin_role_change', 'user', p_user,
            jsonb_build_object('old', v_old, 'new', p_role));
    RETURN 'ok';
END $$;

-- Per-org limit overrides (FR-41). Enforcement reads override, then plan.
CREATE TABLE org_limit_overrides (
    org_id      uuid PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    max_sites   int CHECK (max_sites IS NULL OR max_sites > 0),
    max_routers int CHECK (max_routers IS NULL OR max_routers > 0),
    reason      text NOT NULL CHECK (length(reason) BETWEEN 3 AND 500),
    expires_at  timestamptz,
    set_by      uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE org_limit_overrides ENABLE ROW LEVEL SECURITY;
CREATE POLICY syntropy_platform_admin ON org_limit_overrides TO syntropy_app
    USING (current_setting('syntropy.platform_admin', true) = 'on');

CREATE OR REPLACE FUNCTION syntropy_platform_set_limits(
    p_actor uuid, p_org uuid, p_sites int, p_routers int, p_reason text, p_expires timestamptz)
RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_old jsonb;
BEGIN
    IF current_setting('syntropy.platform_admin', true) IS DISTINCT FROM 'on' THEN
        RAISE EXCEPTION 'platform admin required' USING ERRCODE = '42501';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM organizations WHERE id = p_org) THEN
        RAISE EXCEPTION 'org not found' USING ERRCODE = 'P0002';
    END IF;
    SELECT to_jsonb(o) - 'set_by' INTO v_old FROM org_limit_overrides o WHERE org_id = p_org;
    INSERT INTO org_limit_overrides (org_id, max_sites, max_routers, reason, expires_at, set_by)
    VALUES (p_org, p_sites, p_routers, p_reason, p_expires, p_actor)
    ON CONFLICT (org_id) DO UPDATE SET max_sites = EXCLUDED.max_sites, max_routers = EXCLUDED.max_routers,
        reason = EXCLUDED.reason, expires_at = EXCLUDED.expires_at, set_by = EXCLUDED.set_by, updated_at = now();
    PERFORM syntropy_platform_audit(p_org, p_actor, 'platform.org_limits_set', 'organization', p_org,
            jsonb_build_object('old', v_old, 'max_sites', p_sites, 'max_routers', p_routers,
                               'reason', p_reason, 'expires_at', p_expires));
END $$;

CREATE OR REPLACE FUNCTION syntropy_platform_clear_limits(p_actor uuid, p_org uuid)
RETURNS boolean
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
    IF current_setting('syntropy.platform_admin', true) IS DISTINCT FROM 'on' THEN
        RAISE EXCEPTION 'platform admin required' USING ERRCODE = '42501';
    END IF;
    DELETE FROM org_limit_overrides WHERE org_id = p_org;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    PERFORM syntropy_platform_audit(p_org, p_actor, 'platform.org_limits_clear', 'organization', p_org, '{}'::jsonb);
    RETURN true;
END $$;

-- FR-37 dashboard counts.
CREATE OR REPLACE FUNCTION platform_stats()
RETURNS jsonb
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
    IF current_setting('syntropy.platform_admin', true) IS DISTINCT FROM 'on' THEN
        RAISE EXCEPTION 'platform admin required' USING ERRCODE = '42501';
    END IF;
    RETURN jsonb_build_object(
        'orgs_by_status', COALESCE((SELECT jsonb_object_agg(status, n) FROM (SELECT status, count(*) n FROM organizations GROUP BY status) s), '{}'::jsonb),
        'subscriptions_by_status', COALESCE((SELECT jsonb_object_agg(status, n) FROM (SELECT status, count(*) n FROM org_subscriptions GROUP BY status) s), '{}'::jsonb),
        'routers_total', (SELECT count(*) FROM routers),
        'routers_online', (SELECT count(*) FROM routers WHERE last_handshake_at > now() - interval '5 minutes' OR telemetry_at > now() - interval '5 minutes'),
        'routers_apply_failed', (SELECT count(*) FROM routers WHERE setup_state = 'apply_failed' OR status = 'apply_failed'),
        'vouchers_sold_24h', (SELECT count(*) FROM vouchers WHERE redeemed_at > now() - interval '24 hours'),
        'vouchers_sold_30d', (SELECT count(*) FROM vouchers WHERE redeemed_at > now() - interval '30 days'),
        'active_sessions', (SELECT count(*) FROM radacct WHERE acctstoptime IS NULL AND acctupdatetime > now() - interval '15 minutes'),
        'computed_at', now()
    );
END $$;

-- FR-38 fleet list. Explicit columns only.
CREATE OR REPLACE FUNCTION platform_list_routers(p_org uuid, p_filter text, p_limit int, p_offset int)
RETURNS TABLE(
    id uuid, org_id uuid, org_name text, site_name text, name text, nas_identifier text,
    wg_address text, status text, setup_state text, provision_stage text, online boolean,
    last_seen_at timestamptz, os_version text, board_name text, firmware text,
    bootstrap_frozen boolean, created_at timestamptz, total bigint)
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
    WITH r AS (
        SELECT rt.*, o.name AS oname, s.name AS sname,
               GREATEST(rt.last_handshake_at, rt.telemetry_at) AS seen
        FROM routers rt
        JOIN organizations o ON o.id = rt.org_id
        LEFT JOIN sites s ON s.id = rt.site_id
        WHERE (p_org IS NULL OR rt.org_id = p_org)
    ), f AS (
        SELECT * FROM r
        WHERE p_filter IS NULL OR p_filter = ''
           OR (p_filter = 'online' AND r.seen > now() - interval '5 minutes')
           OR (p_filter = 'offline' AND (r.seen IS NULL OR r.seen <= now() - interval '5 minutes'))
           OR (p_filter = 'offline_1h' AND (r.seen IS NULL OR r.seen <= now() - interval '1 hour'))
           OR (p_filter = 'apply_failed' AND (r.setup_state = 'apply_failed' OR r.status = 'apply_failed'))
    )
    SELECT f.id, f.org_id, f.oname::text, f.sname::text, f.name::text, f.nas_identifier::text,
           host(f.wg_allowed_ip), f.status::text, f.setup_state::text, f.provision_stage::text,
           COALESCE(f.seen > now() - interval '5 minutes', false), f.seen,
           f.os_version::text, f.board_name::text, f.firmware::text,
           f.id = 'bbccb1b3-ad51-463b-a6bc-3fec691eb21b'::uuid, f.created_at,
           count(*) OVER ()
    FROM f
    ORDER BY f.oname, f.name, f.id
    LIMIT LEAST(GREATEST(COALESCE(p_limit, 50), 1), 200) OFFSET GREATEST(COALESCE(p_offset, 0), 0);
END $$;

-- FR-39 router detail. Still no credentials.
CREATE OR REPLACE FUNCTION platform_get_router(p_router uuid)
RETURNS jsonb
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v jsonb;
BEGIN
    IF current_setting('syntropy.platform_admin', true) IS DISTINCT FROM 'on' THEN
        RAISE EXCEPTION 'platform admin required' USING ERRCODE = '42501';
    END IF;
    SELECT jsonb_build_object(
        'id', r.id, 'org_id', r.org_id, 'org_name', o.name, 'site_name', s.name, 'name', r.name,
        'nas_identifier', r.nas_identifier, 'wg_address', host(r.wg_allowed_ip), 'status', r.status,
        'setup_state', r.setup_state, 'provision_stage', r.provision_stage, 'stage_detail', r.stage_detail,
        'stage_updated_at', r.stage_updated_at, 'last_handshake_at', r.last_handshake_at,
        'telemetry_at', r.telemetry_at, 'cpu_load_pct', r.cpu_load_pct, 'memory_used_pct', r.memory_used_pct,
        'disk_used_pct', r.disk_used_pct, 'uptime_sec', r.uptime_sec, 'tx_bps', r.tx_bps, 'rx_bps', r.rx_bps,
        'os_version', r.os_version, 'board_name', r.board_name, 'firmware', r.firmware,
        'enforcement_mode', r.enforcement_mode, 'bootstrap_mode', r.bootstrap_mode,
        'setup_completed_at', r.setup_completed_at, 'hardening_pushed_at', r.hardening_pushed_at,
        'last_apply_report', r.last_apply_report,
        'bootstrap_frozen', r.id = 'bbccb1b3-ad51-463b-a6bc-3fec691eb21b'::uuid,
        'created_at', r.created_at,
        'last_config_job', (SELECT jsonb_build_object('id', j.id, 'status', j.status, 'created_at', j.created_at)
                            FROM router_config_jobs j WHERE j.router_id = r.id ORDER BY j.created_at DESC LIMIT 1))
    INTO v
    FROM routers r
    JOIN organizations o ON o.id = r.org_id
    LEFT JOIN sites s ON s.id = r.site_id
    WHERE r.id = p_router;
    RETURN v;
END $$;

-- FR-40 usage vs limits.
CREATE OR REPLACE FUNCTION platform_org_usage(p_org uuid)
RETURNS jsonb
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_plan record;
    v_ovr record;
BEGIN
    IF current_setting('syntropy.platform_admin', true) IS DISTINCT FROM 'on' THEN
        RAISE EXCEPTION 'platform admin required' USING ERRCODE = '42501';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM organizations WHERE id = p_org) THEN
        RETURN NULL;
    END IF;
    SELECT pl.code, pl.max_sites, pl.max_routers INTO v_plan
    FROM org_subscriptions s JOIN platform_plans pl ON pl.id = s.plan_id WHERE s.org_id = p_org;
    SELECT * INTO v_ovr FROM org_limit_overrides o
    WHERE o.org_id = p_org AND (o.expires_at IS NULL OR o.expires_at > now());
    RETURN jsonb_build_object(
        'sites', (SELECT count(*) FROM sites WHERE org_id = p_org),
        'routers', (SELECT count(*) FROM routers WHERE org_id = p_org),
        'routers_online', (SELECT count(*) FROM routers WHERE org_id = p_org AND GREATEST(last_handshake_at, telemetry_at) > now() - interval '5 minutes'),
        'members', (SELECT count(*) FROM org_members WHERE org_id = p_org AND status = 'active'),
        'vouchers_total', (SELECT count(*) FROM vouchers WHERE org_id = p_org),
        'vouchers_sold_30d', (SELECT count(*) FROM vouchers WHERE org_id = p_org AND redeemed_at > now() - interval '30 days'),
        'active_sessions', (SELECT count(*) FROM entitlements WHERE org_id = p_org AND status = 'active' AND expires_at > now()),
        'plan_code', v_plan.code,
        'plan_max_sites', v_plan.max_sites,
        'plan_max_routers', v_plan.max_routers,
        'override', CASE WHEN v_ovr.org_id IS NULL THEN NULL ELSE jsonb_build_object(
            'max_sites', v_ovr.max_sites, 'max_routers', v_ovr.max_routers, 'reason', v_ovr.reason,
            'expires_at', v_ovr.expires_at, 'updated_at', v_ovr.updated_at) END,
        'max_sites', COALESCE(v_ovr.max_sites, v_plan.max_sites),
        'max_routers', COALESCE(v_ovr.max_routers, v_plan.max_routers)
    );
END $$;

-- FR-53 user search. No password hash, no token hash.
CREATE OR REPLACE FUNCTION platform_search_users(p_q text, p_limit int)
RETURNS TABLE(id uuid, email text, display_name text, status text, is_platform_admin boolean,
              platform_role text, last_login_at timestamptz, created_at timestamptz, memberships jsonb)
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_q text := lower(btrim(COALESCE(p_q, '')));
BEGIN
    IF current_setting('syntropy.platform_admin', true) IS DISTINCT FROM 'on' THEN
        RAISE EXCEPTION 'platform admin required' USING ERRCODE = '42501';
    END IF;
    v_q := replace(replace(replace(v_q, '\', '\\'), '%', '\%'), '_', '\_');
    RETURN QUERY
    SELECT u.id, u.email::text, u.display_name::text, u.status::text, u.is_platform_admin, u.platform_role,
           u.last_login_at, u.created_at,
           COALESCE((SELECT jsonb_agg(jsonb_build_object('org_id', m.org_id, 'org_name', o.name, 'role', m.role, 'status', m.status) ORDER BY o.name)
                     FROM org_members m JOIN organizations o ON o.id = m.org_id WHERE m.user_id = u.id), '[]'::jsonb)
    FROM users u
    WHERE v_q = '' OR lower(u.email::text) LIKE v_q || '%' OR lower(COALESCE(u.display_name, '')) LIKE v_q || '%'
       OR u.id::text = v_q
    ORDER BY u.email
    LIMIT LEAST(GREATEST(COALESCE(p_limit, 50), 1), 200);
END $$;

-- FR-46/47 audit log. Platform rows have org_id NULL or an org.
CREATE OR REPLACE FUNCTION platform_list_audit(
    p_org uuid, p_actor uuid, p_action text, p_from timestamptz, p_to timestamptz, p_limit int, p_offset int)
RETURNS TABLE(id uuid, created_at timestamptz, org_id uuid, org_name text, actor_user_id uuid,
              actor_email text, actor_type text, action text, entity_type text, entity_id uuid,
              metadata jsonb, outcome text, total bigint)
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_action text := replace(replace(replace(COALESCE(p_action, ''), '\', '\\'), '%', '\%'), '_', '\_');
BEGIN
    IF current_setting('syntropy.platform_admin', true) IS DISTINCT FROM 'on' THEN
        RAISE EXCEPTION 'platform admin required' USING ERRCODE = '42501';
    END IF;
    RETURN QUERY
    SELECT a.id, a.created_at, a.org_id, o.name::text, a.actor_user_id, u.email::text, a.actor_type::text,
           a.action::text, a.entity_type::text, a.entity_id, a.metadata, a.outcome::text, count(*) OVER ()
    FROM audit_logs a
    LEFT JOIN organizations o ON o.id = a.org_id
    LEFT JOIN users u ON u.id = a.actor_user_id
    WHERE (p_org IS NULL OR a.org_id = p_org)
      AND (p_actor IS NULL OR a.actor_user_id = p_actor)
      AND (v_action = '' OR a.action LIKE v_action || '%')
      AND (p_from IS NULL OR a.created_at >= p_from)
      AND (p_to IS NULL OR a.created_at < p_to)
    ORDER BY a.created_at DESC, a.id DESC
    LIMIT LEAST(GREATEST(COALESCE(p_limit, 50), 1), 200) OFFSET GREATEST(COALESCE(p_offset, 0), 0);
END $$;

-- FR-50 admin list.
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
           false, u.last_login_at, u.created_at
    FROM users u WHERE u.is_platform_admin ORDER BY u.email;
END $$;

DO $$
DECLARE
    f text;
BEGIN
    FOREACH f IN ARRAY ARRAY[
        'syntropy_platform_live_role(uuid)',
        'syntropy_platform_set_role(uuid, uuid, text)',
        'syntropy_platform_set_limits(uuid, uuid, int, int, text, timestamptz)',
        'syntropy_platform_clear_limits(uuid, uuid)',
        'platform_stats()',
        'platform_list_routers(uuid, text, int, int)',
        'platform_get_router(uuid)',
        'platform_org_usage(uuid)',
        'platform_search_users(text, int)',
        'platform_list_audit(uuid, uuid, text, timestamptz, timestamptz, int, int)',
        'platform_list_admins()'
    ] LOOP
        EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC', f);
        IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
            EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO syntropy_app', f);
        END IF;
    END LOOP;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
        GRANT SELECT ON org_limit_overrides TO syntropy_app;
    END IF;
END $$;
