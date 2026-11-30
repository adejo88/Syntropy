-- Platform console Phase 1: tenant lifecycle writes (FR-42 to FR-45) and the
-- transactional email queue sent by syntropy_worker through Resend (FR-66).

-- Email queue. The body may carry a one-time link; the worker clears body_text
-- once the provider accepts the message, so the link is not kept at rest.
CREATE TABLE platform_emails (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    kind            text NOT NULL CHECK (kind IN ('owner_invite', 'password_reset')),
    org_id          uuid REFERENCES organizations(id) ON DELETE SET NULL,
    user_id         uuid REFERENCES users(id) ON DELETE SET NULL,
    to_email        text NOT NULL,
    subject         text NOT NULL,
    body_text       text,
    template        text NOT NULL,
    status          text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'sending', 'sent', 'failed')),
    attempts        int NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    last_error      text,
    provider_id     text,
    created_by      uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    sent_at         timestamptz
);
CREATE INDEX platform_emails_due ON platform_emails (next_attempt_at) WHERE status = 'queued';
ALTER TABLE platform_emails ENABLE ROW LEVEL SECURITY;
CREATE POLICY syntropy_platform_admin ON platform_emails TO syntropy_app
    USING (current_setting('syntropy.platform_admin', true) = 'on');

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_worker') THEN
        GRANT SELECT, UPDATE ON platform_emails TO syntropy_worker;
        GRANT SELECT ON org_limit_overrides TO syntropy_worker;
    END IF;
END $$;

CREATE OR REPLACE FUNCTION syntropy_platform_guard() RETURNS void
LANGUAGE plpgsql
STABLE
SET search_path = pg_catalog, public
AS $$
BEGIN
    IF current_setting('syntropy.platform_admin', true) IS DISTINCT FROM 'on' THEN
        RAISE EXCEPTION 'platform admin required' USING ERRCODE = '42501';
    END IF;
END $$;

-- FR-42 second half. The org and owner were created by the onboarding
-- pipeline in the API (same path as self-serve, no activation code). This
-- puts the org on the chosen plan as an operator-billed subscription, stores
-- the owner's one-time setup token hash, optionally queues the invite email,
-- and writes the audit rows.
CREATE OR REPLACE FUNCTION syntropy_platform_finish_create(
    p_actor uuid, p_org uuid, p_owner uuid, p_plan uuid,
    p_token_hash bytea, p_token_expires timestamptz,
    p_email_subject text, p_email_body text)
RETURNS uuid
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_email text;
    v_mail uuid;
BEGIN
    PERFORM syntropy_platform_guard();
    IF NOT EXISTS (SELECT 1 FROM platform_plans WHERE id = p_plan AND active) THEN
        RAISE EXCEPTION 'plan not found' USING ERRCODE = 'P0002';
    END IF;
    SELECT email INTO v_email FROM users WHERE id = p_owner;
    IF v_email IS NULL THEN
        RAISE EXCEPTION 'owner not found' USING ERRCODE = 'P0002';
    END IF;
    INSERT INTO org_subscriptions (org_id, plan_id, status, billing_source)
    VALUES (p_org, p_plan, 'active', 'operator')
    ON CONFLICT (org_id) DO UPDATE SET plan_id = EXCLUDED.plan_id, status = 'active',
        billing_source = 'operator', updated_at = now();
    UPDATE users SET setup_token_hash = p_token_hash, setup_token_expires_at = p_token_expires, updated_at = now()
    WHERE id = p_owner;
    PERFORM syntropy_platform_audit(p_org, p_actor, 'platform.org_create', 'organization', p_org,
        jsonb_build_object('plan_id', p_plan, 'owner_user_id', p_owner,
                           'owner_email_sha256', encode(sha256(convert_to(lower(v_email), 'UTF8')), 'hex')));
    IF p_email_body IS NOT NULL THEN
        INSERT INTO platform_emails (kind, org_id, user_id, to_email, subject, body_text, template, created_by)
        VALUES ('owner_invite', p_org, p_owner, v_email, p_email_subject, p_email_body, 'owner_invite.v1', p_actor)
        RETURNING id INTO v_mail;
        PERFORM syntropy_platform_audit(p_org, p_actor, 'platform.owner_invite_sent', 'user', p_owner,
            jsonb_build_object('email_id', v_mail, 'delivery', 'resend'));
    ELSE
        PERFORM syntropy_platform_audit(p_org, p_actor, 'platform.owner_invite_sent', 'user', p_owner,
            jsonb_build_object('delivery', 'console_link'));
    END IF;
    RETURN v_mail;
END $$;

-- FR-43. Rename only.
CREATE OR REPLACE FUNCTION syntropy_platform_update_org(p_actor uuid, p_org uuid, p_name text)
RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_old text;
BEGIN
    PERFORM syntropy_platform_guard();
    p_name := btrim(p_name);
    IF p_name IS NULL OR length(p_name) < 2 OR length(p_name) > 120 THEN
        RETURN 'invalid';
    END IF;
    SELECT name INTO v_old FROM organizations WHERE id = p_org FOR UPDATE;
    IF NOT FOUND THEN
        RETURN 'not_found';
    END IF;
    IF v_old = p_name THEN
        RETURN 'ok';
    END IF;
    UPDATE organizations SET name = p_name, updated_at = now() WHERE id = p_org;
    PERFORM syntropy_platform_audit(p_org, p_actor, 'platform.org_update', 'organization', p_org,
        jsonb_build_object('field', 'name', 'old', v_old, 'new', p_name));
    RETURN 'ok';
END $$;

-- FR-44. The new owner must be an active member. Previous owners become
-- admin. The org always keeps exactly the new owner as owner.
CREATE OR REPLACE FUNCTION syntropy_platform_transfer_owner(p_actor uuid, p_org uuid, p_to uuid, p_confirm_name text)
RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_name text;
    v_from uuid[];
BEGIN
    PERFORM syntropy_platform_guard();
    IF p_org = '506a3ec4-2337-492c-9897-8a0d213bace8'::uuid THEN
        RETURN 'protected';
    END IF;
    SELECT name INTO v_name FROM organizations WHERE id = p_org FOR UPDATE;
    IF NOT FOUND THEN
        RETURN 'not_found';
    END IF;
    IF p_confirm_name IS DISTINCT FROM v_name THEN
        RETURN 'name_mismatch';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM org_members m JOIN users u ON u.id = m.user_id
        WHERE m.org_id = p_org AND m.user_id = p_to AND m.status = 'active' AND u.status = 'active'
    ) THEN
        RETURN 'not_member';
    END IF;
    SELECT array_agg(user_id) INTO v_from FROM org_members WHERE org_id = p_org AND role = 'owner' AND user_id <> p_to;
    UPDATE org_members SET role = 'owner' WHERE org_id = p_org AND user_id = p_to;
    UPDATE org_members SET role = 'admin' WHERE org_id = p_org AND role = 'owner' AND user_id <> p_to;
    PERFORM syntropy_platform_audit(p_org, p_actor, 'platform.org_owner_transfer', 'organization', p_org,
        jsonb_build_object('from', COALESCE(to_jsonb(v_from), '[]'::jsonb), 'to', p_to));
    RETURN 'ok';
END $$;

-- FR-45. Extend a trial. A past_due org that was trialing goes back to
-- trialing with the new end. Never calls Paystack (database only).
CREATE OR REPLACE FUNCTION syntropy_platform_extend_trial(p_actor uuid, p_org uuid, p_days int, p_reason text)
RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    s record;
    v_new timestamptz;
BEGIN
    PERFORM syntropy_platform_guard();
    IF p_days IS NULL OR p_days < 1 OR p_days > 365 OR length(btrim(COALESCE(p_reason, ''))) < 3 THEN
        RETURN 'invalid';
    END IF;
    SELECT * INTO s FROM org_subscriptions WHERE org_id = p_org FOR UPDATE;
    IF NOT FOUND THEN
        RETURN 'not_found';
    END IF;
    IF s.status NOT IN ('trialing', 'past_due', 'pending') THEN
        RETURN 'not_trialing';
    END IF;
    v_new := GREATEST(COALESCE(s.trial_ends_at, now()), now()) + make_interval(days => p_days);
    UPDATE org_subscriptions SET status = 'trialing', trial_ends_at = v_new, past_due_until = NULL, updated_at = now()
    WHERE org_id = p_org;
    PERFORM syntropy_platform_audit(p_org, p_actor, 'platform.subscription_extend', 'organization', p_org,
        jsonb_build_object('old', jsonb_build_object('status', s.status, 'trial_ends_at', s.trial_ends_at),
                           'new', jsonb_build_object('status', 'trialing', 'trial_ends_at', v_new),
                           'days', p_days, 'reason', btrim(p_reason)));
    RETURN 'ok';
END $$;

-- FR-45 comp: operator-billed and active, with no end date.
CREATE OR REPLACE FUNCTION syntropy_platform_comp(p_actor uuid, p_org uuid, p_reason text)
RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    s record;
BEGIN
    PERFORM syntropy_platform_guard();
    IF length(btrim(COALESCE(p_reason, ''))) < 3 THEN
        RETURN 'invalid';
    END IF;
    SELECT * INTO s FROM org_subscriptions WHERE org_id = p_org FOR UPDATE;
    IF NOT FOUND THEN
        RETURN 'not_found';
    END IF;
    UPDATE org_subscriptions SET status = 'active', billing_source = 'operator', past_due_until = NULL,
        trial_ends_at = NULL, cancel_at_period_end = false, updated_at = now()
    WHERE org_id = p_org;
    PERFORM syntropy_platform_audit(p_org, p_actor, 'platform.subscription_comp', 'organization', p_org,
        jsonb_build_object('old', jsonb_build_object('status', s.status, 'billing_source', s.billing_source,
                                                     'trial_ends_at', s.trial_ends_at),
                           'new', jsonb_build_object('status', 'active', 'billing_source', 'operator'),
                           'reason', btrim(p_reason)));
    RETURN 'ok';
END $$;

-- Delivery log (FR-66). The body is never returned.
CREATE OR REPLACE FUNCTION platform_list_emails(p_status text, p_limit int)
RETURNS TABLE(id uuid, kind text, org_id uuid, to_email text, subject text, status text, attempts int,
              last_error text, created_at timestamptz, sent_at timestamptz)
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
    PERFORM syntropy_platform_guard();
    RETURN QUERY
    SELECT e.id, e.kind, e.org_id, e.to_email, e.subject, e.status, e.attempts, e.last_error, e.created_at, e.sent_at
    FROM platform_emails e
    WHERE p_status IS NULL OR p_status = '' OR e.status = p_status
    ORDER BY e.created_at DESC
    LIMIT LEAST(GREATEST(COALESCE(p_limit, 50), 1), 200);
END $$;

-- Worker side: audit a delivery outcome. Runs as syntropy_worker.
CREATE OR REPLACE FUNCTION syntropy_platform_email_outcome(p_email uuid, p_ok boolean, p_error text)
RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    e record;
BEGIN
    SELECT * INTO e FROM platform_emails WHERE id = p_email;
    IF NOT FOUND THEN
        RETURN;
    END IF;
    INSERT INTO audit_logs (org_id, actor_type, action, entity_type, entity_id, metadata)
    VALUES (e.org_id, 'system', CASE WHEN p_ok THEN 'platform.email_sent' ELSE 'platform.email_failed' END,
            'email', e.id, jsonb_build_object('kind', e.kind, 'attempts', e.attempts, 'error', p_error));
END $$;

DO $$
DECLARE
    f text;
BEGIN
    REVOKE ALL ON FUNCTION syntropy_platform_guard() FROM PUBLIC;
    REVOKE ALL ON FUNCTION syntropy_platform_email_outcome(uuid, boolean, text) FROM PUBLIC;
    FOREACH f IN ARRAY ARRAY[
        'syntropy_platform_guard()',
        'syntropy_platform_finish_create(uuid, uuid, uuid, uuid, bytea, timestamptz, text, text)',
        'syntropy_platform_update_org(uuid, uuid, text)',
        'syntropy_platform_transfer_owner(uuid, uuid, uuid, text)',
        'syntropy_platform_extend_trial(uuid, uuid, int, text)',
        'syntropy_platform_comp(uuid, uuid, text)',
        'platform_list_emails(text, int)'
    ] LOOP
        EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC', f);
        IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
            EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO syntropy_app', f);
        END IF;
    END LOOP;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_worker') THEN
        GRANT EXECUTE ON FUNCTION syntropy_platform_email_outcome(uuid, boolean, text) TO syntropy_worker;
    END IF;
END $$;
