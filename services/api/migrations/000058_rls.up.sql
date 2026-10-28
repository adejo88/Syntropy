-- Row level security for syntropy_app. Not FORCE: table owners and
-- SECURITY DEFINER finance functions keep bypassing. RADIUS tables
-- (radcheck, radreply, radacct, radpostauth, radusergroup, radgroupcheck,
-- radgroupreply, radreply_auth, nas, nasreload) stay without RLS.
-- syntropy_worker is created BYPASSRLS by deploy/compose/pg-sync-roles.sh
-- (password is POSTGRES_WORKER_PASSWORD, not in git). Grants below apply
-- when that role already exists.
-- host_service_inventory and finance_accounts have no org_id and are excluded.
-- users, refresh_tokens, activation_codes, hub_ip_allocator, audit_evidence_keys
-- stay out. session_bindings is scoped through entitlements. entitlement_outage_credits
-- has no org_id; the policy joins entitlements.

ALTER TABLE enrollment_tokens ADD COLUMN IF NOT EXISTS org_id uuid;

UPDATE enrollment_tokens t
SET org_id = r.org_id
FROM routers r
WHERE t.router_id = r.id AND t.org_id IS NULL;

DELETE FROM enrollment_tokens WHERE org_id IS NULL;

ALTER TABLE enrollment_tokens ALTER COLUMN org_id SET NOT NULL;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'enrollment_tokens_org_id_fkey'
  ) THEN
    ALTER TABLE enrollment_tokens
      ADD CONSTRAINT enrollment_tokens_org_id_fkey
      FOREIGN KEY (org_id) REFERENCES organizations(id) ON DELETE CASCADE;
  END IF;
END $$;

CREATE OR REPLACE FUNCTION enrollment_tokens_fill_org() RETURNS trigger
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
  IF NEW.org_id IS NULL THEN
    SELECT r.org_id INTO NEW.org_id FROM routers r WHERE r.id = NEW.router_id;
  END IF;
  RETURN NEW;
END $$;

DROP TRIGGER IF EXISTS enrollment_tokens_fill_org ON enrollment_tokens;
CREATE TRIGGER enrollment_tokens_fill_org
  BEFORE INSERT ON enrollment_tokens
  FOR EACH ROW EXECUTE FUNCTION enrollment_tokens_fill_org();

CREATE OR REPLACE FUNCTION syntropy_login_membership(p_user uuid)
RETURNS TABLE(org_id uuid, role text, outcome text)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
  SELECT picked.org_id, picked.role, picked.outcome
  FROM (
    SELECT om.org_id, om.role::text AS role, 'ok'::text AS outcome
    FROM org_members om
    JOIN organizations o ON o.id = om.org_id
    WHERE om.user_id = p_user AND om.status = 'active' AND o.status = 'active'
    ORDER BY COALESCE(om.joined_at, om.created_at) DESC
    LIMIT 1
  ) picked
  UNION ALL
  SELECT NULL::uuid, NULL::text,
    CASE WHEN EXISTS (
      SELECT 1 FROM org_members om
      JOIN organizations o ON o.id = om.org_id
      WHERE om.user_id = p_user AND om.status = 'active' AND o.status <> 'active'
    ) THEN 'org_not_active' ELSE 'none' END
  WHERE NOT EXISTS (
    SELECT 1 FROM org_members om
    JOIN organizations o ON o.id = om.org_id
    WHERE om.user_id = p_user AND om.status = 'active' AND o.status = 'active'
  );
$$;

CREATE OR REPLACE FUNCTION syntropy_list_memberships(p_user uuid)
RETURNS TABLE(org_id uuid, org_name text, role text, status text)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
  SELECT om.org_id, o.name::text, om.role::text, om.status::text
  FROM org_members om
  JOIN organizations o ON o.id = om.org_id
  WHERE om.user_id = p_user AND om.status = 'active' AND o.status = 'active'
  ORDER BY o.name;
$$;

CREATE OR REPLACE FUNCTION syntropy_refresh_member(p_user uuid, p_org uuid)
RETURNS TABLE(email text, user_status text, is_platform_admin boolean, role text, member_status text, org_status text)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
  SELECT u.email::text, u.status::text, u.is_platform_admin, m.role::text, m.status::text, o.status::text
  FROM users u
  JOIN org_members m ON m.user_id = u.id AND m.org_id = p_org
  JOIN organizations o ON o.id = m.org_id
  WHERE u.id = p_user;
$$;

CREATE OR REPLACE FUNCTION syntropy_switch_member(p_user uuid, p_org uuid)
RETURNS TABLE(role text, org_status text)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
  SELECT om.role::text, o.status::text
  FROM org_members om
  JOIN organizations o ON o.id = om.org_id
  WHERE om.user_id = p_user AND om.org_id = p_org AND om.status = 'active';
$$;

CREATE OR REPLACE FUNCTION syntropy_resolve_router_slug(
  p_slug text,
  p_sole boolean DEFAULT false,
  p_active_org_only boolean DEFAULT true
)
RETURNS TABLE (
  id uuid,
  org_id uuid,
  site_id uuid,
  name text,
  portal_slug text,
  nas_identifier text,
  enforcement_mode text,
  hotspot_login_base_url text,
  hotspot_dns_name text,
  wg_public_key text,
  wg_allowed_ip text,
  status text,
  last_handshake_at timestamptz,
  created_at timestamptz,
  updated_at timestamptz,
  site_name text,
  org_status text
)
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
  n integer;
  only_slug text;
BEGIN
  RETURN QUERY
  SELECT r.id, r.org_id, r.site_id, r.name, r.portal_slug, r.nas_identifier, r.enforcement_mode,
         r.hotspot_login_base_url, r.hotspot_dns_name, r.wg_public_key, r.wg_allowed_ip::text, r.status,
         r.last_handshake_at, r.created_at, r.updated_at, s.name, o.status
  FROM routers r
  JOIN sites s ON s.id = r.site_id
  JOIN organizations o ON o.id = r.org_id
  WHERE r.portal_slug = p_slug
    AND r.status <> 'disabled'
    AND (NOT p_active_org_only OR o.status = 'active');
  IF FOUND THEN
    RETURN;
  END IF;
  IF NOT p_sole OR p_slug IS DISTINCT FROM 'main' THEN
    RETURN;
  END IF;
  SELECT count(*)::integer, min(r.portal_slug)
    INTO n, only_slug
  FROM routers r
  JOIN organizations o ON o.id = r.org_id
  WHERE r.status <> 'disabled'
    AND (NOT p_active_org_only OR o.status = 'active');
  IF n IS DISTINCT FROM 1 THEN
    RETURN;
  END IF;
  RETURN QUERY
  SELECT r.id, r.org_id, r.site_id, r.name, r.portal_slug, r.nas_identifier, r.enforcement_mode,
         r.hotspot_login_base_url, r.hotspot_dns_name, r.wg_public_key, r.wg_allowed_ip::text, r.status,
         r.last_handshake_at, r.created_at, r.updated_at, s.name, o.status
  FROM routers r
  JOIN sites s ON s.id = r.site_id
  JOIN organizations o ON o.id = r.org_id
  WHERE r.portal_slug = only_slug
    AND r.status <> 'disabled'
    AND (NOT p_active_org_only OR o.status = 'active');
END $$;

CREATE OR REPLACE FUNCTION syntropy_agent_by_phone(p_phone text, p_org uuid DEFAULT NULL)
RETURNS TABLE (
  id uuid,
  org_id uuid,
  name text,
  phone text,
  pin_hash text,
  wallet_balance_kobo bigint,
  commission_rate numeric,
  status text,
  created_at timestamptz
)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
  SELECT a.id, a.org_id, a.name, a.phone, a.pin_hash, a.wallet_balance_kobo, a.commission_rate, a.status, a.created_at
  FROM agents a
  WHERE a.phone = p_phone AND a.status = 'active'
    AND (p_org IS NULL OR a.org_id = p_org)
  LIMIT 2;
$$;

CREATE OR REPLACE FUNCTION syntropy_webhook_org(p_token text, p_provider text DEFAULT NULL)
RETURNS uuid
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
  SELECT s.org_id FROM (
    SELECT org_id FROM payment_provider_credentials
    WHERE webhook_path_token = p_token
      AND (p_provider IS NULL OR p_provider = '' OR provider = p_provider)
    UNION ALL
    SELECT org_id FROM paystack_credentials
    WHERE webhook_path_token = p_token
      AND (p_provider IS NULL OR p_provider = '' OR p_provider = 'paystack')
    UNION ALL
    SELECT org_id FROM comms_credentials
    WHERE telegram_webhook_path_token = p_token
      AND (p_provider IS NULL OR p_provider = '' OR p_provider = 'telegram')
  ) s
  LIMIT 1;
$$;

CREATE OR REPLACE FUNCTION syntropy_enrollment_org(p_token_hash text)
RETURNS TABLE (
  id uuid,
  router_id uuid,
  org_id uuid,
  nas_identifier text,
  expires_at timestamptz,
  consumed_at timestamptz,
  revoked_at timestamptz
)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
  SELECT t.id, t.router_id, r.org_id, r.nas_identifier, t.expires_at, t.consumed_at, t.revoked_at
  FROM enrollment_tokens t
  JOIN routers r ON r.id = t.router_id
  WHERE t.token_hash = p_token_hash;
$$;

CREATE OR REPLACE FUNCTION syntropy_customer_session_org(p_hash bytea)
RETURNS uuid
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
  SELECT s.org_id
  FROM customer_account_sessions s
  JOIN customer_accounts a ON a.id = s.account_id AND a.org_id = s.org_id AND a.status = 'active'
  WHERE s.token_hash = p_hash
    AND s.revoked_at IS NULL
    AND s.expires_at > now()
    AND s.last_seen_at > now() - interval '7 days';
$$;

CREATE OR REPLACE FUNCTION syntropy_bootstrap_artifact(p_token text)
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
  portal_slug text
)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
  SELECT a.id, a.org_id, a.rsc_body, a.rsc_body_ciphertext, a.rsc_body_dek_wrapped,
         a.rsc_body_kms_key_id, a.rsc_body_key_version,
         a.expires_at, a.max_downloads, a.download_count, a.revoked_at, r.portal_slug
  FROM router_bootstrap_artifacts a
  JOIN routers r ON r.id = a.router_id
  WHERE a.path_token = p_token;
$$;

CREATE OR REPLACE FUNCTION syntropy_insert_organization(p_id uuid, p_name text, p_owner uuid)
RETURNS uuid
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
  INSERT INTO organizations (id, name) VALUES (p_id, p_name);
  INSERT INTO org_members (org_id, user_id, role, status, joined_at)
  VALUES (p_id, p_owner, 'owner', 'active', now());
  RETURN p_id;
END $$;

CREATE OR REPLACE FUNCTION syntropy_payment_intent_org(p_id uuid)
RETURNS TABLE(org_id uuid, customer_account_id uuid)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
  SELECT pi.org_id, pi.customer_account_id FROM payment_intents pi WHERE pi.id = p_id;
$$;

CREATE OR REPLACE FUNCTION syntropy_entitlement_org(p_id uuid)
RETURNS TABLE(org_id uuid, customer_account_id uuid)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
  SELECT e.org_id, e.customer_account_id FROM entitlements e WHERE e.id = p_id;
$$;

CREATE OR REPLACE FUNCTION platform_list_organizations()
RETURNS TABLE(id uuid, name text, status text, created_at timestamptz)
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
  IF current_setting('syntropy.platform_admin', true) IS DISTINCT FROM 'on' THEN
    RETURN;
  END IF;
  RETURN QUERY
  SELECT o.id, o.name::text, o.status::text, o.created_at
  FROM organizations o
  ORDER BY o.created_at;
END $$;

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

REVOKE ALL ON FUNCTION syntropy_login_membership(uuid) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_list_memberships(uuid) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_refresh_member(uuid, uuid) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_switch_member(uuid, uuid) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_resolve_router_slug(text, boolean, boolean) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_agent_by_phone(text, uuid) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_webhook_org(text, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_enrollment_org(text) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_customer_session_org(bytea) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_bootstrap_artifact(text) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_insert_organization(uuid, text, uuid) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_payment_intent_org(uuid) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_entitlement_org(uuid) FROM PUBLIC;
REVOKE ALL ON FUNCTION platform_list_organizations() FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_platform_set_org_status(uuid, text, uuid) FROM PUBLIC;

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT EXECUTE ON FUNCTION syntropy_login_membership(uuid) TO syntropy_app;
    GRANT EXECUTE ON FUNCTION syntropy_list_memberships(uuid) TO syntropy_app;
    GRANT EXECUTE ON FUNCTION syntropy_refresh_member(uuid, uuid) TO syntropy_app;
    GRANT EXECUTE ON FUNCTION syntropy_switch_member(uuid, uuid) TO syntropy_app;
    GRANT EXECUTE ON FUNCTION syntropy_resolve_router_slug(text, boolean, boolean) TO syntropy_app;
    GRANT EXECUTE ON FUNCTION syntropy_agent_by_phone(text, uuid) TO syntropy_app;
    GRANT EXECUTE ON FUNCTION syntropy_webhook_org(text, text) TO syntropy_app;
    GRANT EXECUTE ON FUNCTION syntropy_enrollment_org(text) TO syntropy_app;
    GRANT EXECUTE ON FUNCTION syntropy_customer_session_org(bytea) TO syntropy_app;
    GRANT EXECUTE ON FUNCTION syntropy_bootstrap_artifact(text) TO syntropy_app;
    GRANT EXECUTE ON FUNCTION syntropy_insert_organization(uuid, text, uuid) TO syntropy_app;
    GRANT EXECUTE ON FUNCTION syntropy_payment_intent_org(uuid) TO syntropy_app;
    GRANT EXECUTE ON FUNCTION syntropy_entitlement_org(uuid) TO syntropy_app;
    GRANT EXECUTE ON FUNCTION platform_list_organizations() TO syntropy_app;
    GRANT EXECUTE ON FUNCTION syntropy_platform_set_org_status(uuid, text, uuid) TO syntropy_app;
  END IF;
END $$;

DO $$
DECLARE t text;
  standard text[] := ARRAY[
    'org_members', 'sites', 'routers', 'packages', 'payment_intents', 'payments',
    'entitlements', 'vouchers', 'voucher_batches', 'agents', 'wallet_ledger', 'outbox',
    'customers', 'devices', 'wg_peers', 'customer_accounts', 'customer_account_sessions',
    'customer_account_settings', 'customer_claims', 'customer_account_recoveries',
    'customer_wallet_txns', 'paystack_credentials', 'comms_credentials',
    'payment_provider_credentials', 'router_bootstrap_artifacts', 'webhook_events',
    'enrollment_tokens', 'expense_ledger', 'notification_logs', 'grace_grants',
    'portal_rate_counters', 'org_network_profiles', 'org_provision_jobs',
    'router_config_jobs', 'router_outages', 'router_access_points', 'site_media',
    'member_push_devices', 'finance_journals', 'finance_lines', 'finance_period_closes',
    'finance_refunds', 'finance_provider_events', 'finance_settlements',
    'finance_settlement_payments', 'finance_bank_matches', 'finance_payment_observations',
    'finance_expense_payments', 'finance_contracts'
  ];
BEGIN
  FOREACH t IN ARRAY standard LOOP
    EXECUTE format('ALTER TABLE public.%I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format($f$
      CREATE POLICY syntropy_org ON public.%I
      TO syntropy_app
      USING (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid)
      WITH CHECK (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid)
    $f$, t);
  END LOOP;
END $$;

ALTER TABLE organizations ENABLE ROW LEVEL SECURITY;
CREATE POLICY syntropy_org ON organizations
  TO syntropy_app
  USING (id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid)
  WITH CHECK (id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid);

ALTER TABLE session_bindings ENABLE ROW LEVEL SECURITY;
CREATE POLICY syntropy_org ON session_bindings
  TO syntropy_app
  USING (EXISTS (
    SELECT 1 FROM entitlements e
    WHERE e.id = session_bindings.entitlement_id
      AND e.org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid
  ))
  WITH CHECK (EXISTS (
    SELECT 1 FROM entitlements e
    WHERE e.id = session_bindings.entitlement_id
      AND e.org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid
  ));

ALTER TABLE router_presence ENABLE ROW LEVEL SECURITY;
CREATE POLICY syntropy_org ON router_presence
  TO syntropy_app
  USING (EXISTS (
    SELECT 1 FROM routers r
    WHERE r.id = router_presence.router_id
      AND r.org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid
  ))
  WITH CHECK (EXISTS (
    SELECT 1 FROM routers r
    WHERE r.id = router_presence.router_id
      AND r.org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid
  ));

ALTER TABLE entitlement_outage_credits ENABLE ROW LEVEL SECURITY;
CREATE POLICY syntropy_org ON entitlement_outage_credits
  TO syntropy_app
  USING (EXISTS (
    SELECT 1 FROM entitlements e
    WHERE e.id = entitlement_outage_credits.entitlement_id
      AND e.org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid
  ))
  WITH CHECK (EXISTS (
    SELECT 1 FROM entitlements e
    WHERE e.id = entitlement_outage_credits.entitlement_id
      AND e.org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid
  ));

ALTER TABLE audit_logs ENABLE ROW LEVEL SECURITY;
CREATE POLICY syntropy_org_read ON audit_logs
  FOR SELECT TO syntropy_app
  USING (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid);
CREATE POLICY syntropy_org_insert ON audit_logs
  FOR INSERT TO syntropy_app
  WITH CHECK (
    CASE
      WHEN NULLIF(current_setting('syntropy.org_id', true), '') IS NULL THEN org_id IS NULL
      ELSE org_id IS NOT DISTINCT FROM NULLIF(current_setting('syntropy.org_id', true), '')::uuid
    END
  );

ALTER TABLE audit_logs_archive ENABLE ROW LEVEL SECURITY;
CREATE POLICY syntropy_org_read ON audit_logs_archive
  FOR SELECT TO syntropy_app
  USING (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid);
CREATE POLICY syntropy_org_insert ON audit_logs_archive
  FOR INSERT TO syntropy_app
  WITH CHECK (
    CASE
      WHEN NULLIF(current_setting('syntropy.org_id', true), '') IS NULL THEN org_id IS NULL
      ELSE org_id IS NOT DISTINCT FROM NULLIF(current_setting('syntropy.org_id', true), '')::uuid
    END
  );

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_worker') THEN
    GRANT USAGE ON SCHEMA public TO syntropy_worker;
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO syntropy_worker;
    GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO syntropy_worker;
    GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA public TO syntropy_worker;
  END IF;
END $$;

DO $$
DECLARE r text;
BEGIN
  IF to_regclass('public.nas') IS NULL THEN
    RETURN;
  END IF;
  FOREACH r IN ARRAY ARRAY['syntropy_app', 'syntropy_worker', 'syntropy_radius']
  LOOP
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = r) THEN
      EXECUTE format('REVOKE SELECT ON TABLE public.nas FROM %I', r);
      EXECUTE format('GRANT SELECT (id, nasname, shortname, type, ports, server, community, description, org_id, router_id) ON TABLE public.nas TO %I', r);
    END IF;
  END LOOP;
END $$;
