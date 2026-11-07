DO $$
DECLARE t text;
  standard text[] := ARRAY[
    'organizations', 'org_members', 'sites', 'routers', 'packages', 'payment_intents', 'payments',
    'entitlements', 'vouchers', 'voucher_batches', 'agents', 'wallet_ledger', 'outbox',
    'customers', 'devices', 'wg_peers', 'customer_accounts', 'customer_account_sessions',
    'customer_account_settings', 'customer_claims', 'customer_account_recoveries',
    'customer_wallet_txns', 'paystack_credentials', 'comms_credentials',
    'payment_provider_credentials', 'router_bootstrap_artifacts', 'webhook_events',
    'enrollment_tokens', 'expense_ledger', 'notification_logs', 'grace_grants',
    'portal_rate_counters', 'org_network_profiles', 'org_provision_jobs',
    'router_config_jobs', 'router_outages', 'router_access_points', 'site_media',
    'member_push_devices', 'session_bindings', 'router_presence', 'entitlement_outage_credits',
    'finance_journals', 'finance_lines', 'finance_period_closes',
    'finance_refunds', 'finance_provider_events', 'finance_settlements',
    'finance_settlement_payments', 'finance_bank_matches', 'finance_payment_observations',
    'finance_expense_payments', 'finance_contracts'
  ];
BEGIN
  FOREACH t IN ARRAY standard LOOP
    IF to_regclass('public.' || t) IS NOT NULL THEN
      EXECUTE format('DROP POLICY IF EXISTS syntropy_org ON public.%I', t);
      EXECUTE format('ALTER TABLE public.%I DISABLE ROW LEVEL SECURITY', t);
    END IF;
  END LOOP;
  IF to_regclass('public.audit_logs') IS NOT NULL THEN
    DROP POLICY IF EXISTS syntropy_org_read ON audit_logs;
    DROP POLICY IF EXISTS syntropy_org_insert ON audit_logs;
    ALTER TABLE audit_logs DISABLE ROW LEVEL SECURITY;
  END IF;
  IF to_regclass('public.audit_logs_archive') IS NOT NULL THEN
    DROP POLICY IF EXISTS syntropy_org_read ON audit_logs_archive;
    DROP POLICY IF EXISTS syntropy_org_insert ON audit_logs_archive;
    ALTER TABLE audit_logs_archive DISABLE ROW LEVEL SECURITY;
  END IF;
END $$;

DROP FUNCTION IF EXISTS syntropy_login_membership(uuid);
DROP FUNCTION IF EXISTS syntropy_list_memberships(uuid);
DROP FUNCTION IF EXISTS syntropy_refresh_member(uuid, uuid);
DROP FUNCTION IF EXISTS syntropy_switch_member(uuid, uuid);
DROP FUNCTION IF EXISTS syntropy_resolve_router_slug(text, boolean, boolean);
DROP FUNCTION IF EXISTS syntropy_agent_by_phone(text, uuid);
DROP FUNCTION IF EXISTS syntropy_webhook_org(text, text);
DROP FUNCTION IF EXISTS syntropy_enrollment_org(text);
DROP FUNCTION IF EXISTS syntropy_customer_session_org(bytea);
DROP FUNCTION IF EXISTS syntropy_bootstrap_artifact(text);
DROP FUNCTION IF EXISTS syntropy_insert_organization(uuid, text, uuid);
DROP FUNCTION IF EXISTS syntropy_payment_intent_org(uuid);
DROP FUNCTION IF EXISTS syntropy_entitlement_org(uuid);
DROP FUNCTION IF EXISTS platform_list_organizations();
DROP FUNCTION IF EXISTS syntropy_platform_set_org_status(uuid, text, uuid);

DROP TRIGGER IF EXISTS enrollment_tokens_fill_org ON enrollment_tokens;
DROP FUNCTION IF EXISTS enrollment_tokens_fill_org();

ALTER TABLE enrollment_tokens DROP CONSTRAINT IF EXISTS enrollment_tokens_org_id_fkey;
ALTER TABLE enrollment_tokens DROP COLUMN IF EXISTS org_id;
