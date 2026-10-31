-- Syntropy's fee, separate from a venue payment book.
-- syntropy_radius gets no grant. RADIUS is unchanged until site authorization
-- is enforced. Not FORCE: table owners and these definers keep bypassing.
-- The backfill is active/operator. It does not suspend any company.

CREATE TABLE platform_plans (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code                text NOT NULL UNIQUE,
    interval            text NOT NULL CHECK (interval IN ('monthly')),
    amount_kobo         bigint CHECK (amount_kobo IS NULL OR amount_kobo > 0),
    currency            text NOT NULL DEFAULT 'NGN' CHECK (currency = 'NGN'),
    max_sites           int NOT NULL CHECK (max_sites > 0),
    max_routers         int NOT NULL CHECK (max_routers > 0),
    paystack_plan_code  text UNIQUE,
    active              boolean NOT NULL DEFAULT true,
    created_at          timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE org_subscriptions (
    org_id                      uuid PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    plan_id                     uuid REFERENCES platform_plans(id),
    status                      text NOT NULL CHECK (status IN (
                                    'pending', 'trialing', 'active', 'past_due', 'suspended')),
    billing_source              text NOT NULL CHECK (billing_source IN ('paystack', 'operator')),
    trial_ends_at               timestamptz,
    past_due_until              timestamptz,
    current_period_end          timestamptz,
    cancel_at_period_end        boolean NOT NULL DEFAULT false,
    paystack_customer_code      text,
    paystack_subscription_code  text,
    created_at                  timestamptz NOT NULL DEFAULT now(),
    updated_at                  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_org_subscriptions_trial
    ON org_subscriptions (trial_ends_at)
    WHERE status = 'trialing' AND trial_ends_at IS NOT NULL;
CREATE INDEX idx_org_subscriptions_past_due
    ON org_subscriptions (past_due_until)
    WHERE status = 'past_due' AND past_due_until IS NOT NULL;

CREATE TABLE platform_invoices (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    provider            text NOT NULL DEFAULT 'paystack',
    provider_reference  text,
    provider_invoice    text,
    amount_kobo         bigint NOT NULL CHECK (amount_kobo >= 0),
    currency            text NOT NULL DEFAULT 'NGN' CHECK (currency = 'NGN'),
    status              text NOT NULL CHECK (status IN ('pending', 'success', 'failed', 'refunded')),
    paid_at             timestamptz,
    raw_event_sha256    bytea NOT NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_reference)
);
CREATE INDEX idx_platform_invoices_org ON platform_invoices (org_id, created_at DESC);

CREATE TABLE platform_webhook_events (
    provider_event_key  text PRIMARY KEY,
    event_name          text NOT NULL,
    org_id              uuid REFERENCES organizations(id) ON DELETE SET NULL,
    received_at         timestamptz NOT NULL DEFAULT now()
);

INSERT INTO org_subscriptions (org_id, status, billing_source)
SELECT id, 'active', 'operator' FROM organizations
WHERE NOT EXISTS (
    SELECT 1 FROM org_subscriptions s WHERE s.org_id = organizations.id
);

CREATE OR REPLACE FUNCTION syntropy_platform_put_invoice(
    p_org uuid,
    p_reference text,
    p_invoice text,
    p_amount bigint,
    p_status text,
    p_paid_at timestamptz,
    p_raw_sha bytea
) RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
    IF p_org IS NULL OR p_amount IS NULL THEN
        RETURN;
    END IF;
    INSERT INTO platform_invoices (
        org_id, provider, provider_reference, provider_invoice,
        amount_kobo, status, paid_at, raw_event_sha256
    ) VALUES (
        p_org, 'paystack', NULLIF(p_reference, ''), NULLIF(p_invoice, ''),
        p_amount, p_status, p_paid_at, p_raw_sha
    )
    ON CONFLICT (provider, provider_reference) DO UPDATE
    SET status = EXCLUDED.status,
        paid_at = COALESCE(platform_invoices.paid_at, EXCLUDED.paid_at),
        provider_invoice = COALESCE(platform_invoices.provider_invoice, EXCLUDED.provider_invoice),
        amount_kobo = EXCLUDED.amount_kobo,
        raw_event_sha256 = EXCLUDED.raw_event_sha256
    WHERE platform_invoices.org_id = EXCLUDED.org_id;
END $$;

-- Webhook writes have no tenant GUC and must not touch another company.
-- authorization_code is not a parameter and is not stored.
CREATE OR REPLACE FUNCTION syntropy_platform_apply_webhook(
    p_key text,
    p_event text,
    p_org uuid,
    p_amount bigint,
    p_reference text,
    p_invoice text,
    p_customer text,
    p_subscription text,
    p_period_end timestamptz,
    p_event_at timestamptz,
    p_raw_sha bytea,
    p_past_due_days integer,
    p_invoice_status text
) RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_org uuid := p_org;
    v_plan_id uuid;
    v_plan_amount bigint;
    v_inserted integer;
BEGIN
    IF v_org IS NULL AND p_subscription IS NOT NULL AND p_subscription <> '' THEN
        SELECT s.org_id INTO v_org
        FROM org_subscriptions s
        WHERE s.paystack_subscription_code = p_subscription
        LIMIT 1;
    END IF;
    IF v_org IS NULL AND p_customer IS NOT NULL AND p_customer <> '' THEN
        SELECT s.org_id INTO v_org
        FROM org_subscriptions s
        WHERE s.paystack_customer_code = p_customer
        LIMIT 1;
    END IF;
    IF v_org IS NULL AND p_reference IS NOT NULL AND p_reference <> '' THEN
        SELECT i.org_id INTO v_org
        FROM platform_invoices i
        WHERE i.provider = 'paystack' AND i.provider_reference = p_reference
        LIMIT 1;
    END IF;
    IF v_org IS NOT NULL AND NOT EXISTS (SELECT 1 FROM organizations o WHERE o.id = v_org) THEN
        v_org := NULL;
    END IF;

    INSERT INTO platform_webhook_events (provider_event_key, event_name, org_id)
    VALUES (p_key, p_event, v_org)
    ON CONFLICT (provider_event_key) DO NOTHING;
    GET DIAGNOSTICS v_inserted = ROW_COUNT;
    IF v_inserted = 0 THEN
        RETURN 'duplicate';
    END IF;

    IF p_event NOT IN (
        'charge.success', 'subscription.create', 'subscription.disable',
        'subscription.not_renew', 'invoice.create', 'invoice.update', 'invoice.payment_failed'
    ) OR v_org IS NULL THEN
        RETURN 'recorded';
    END IF;

    -- Operator companies are not on the platform Paystack account. The event
    -- is already stored; do not move status, plan, codes, or period fields.
    IF EXISTS (
        SELECT 1 FROM org_subscriptions s
        WHERE s.org_id = v_org AND s.billing_source = 'operator'
    ) THEN
        RETURN 'recorded';
    END IF;

    SELECT pl.id, pl.amount_kobo INTO v_plan_id, v_plan_amount
    FROM org_subscriptions s
    JOIN platform_plans pl ON pl.id = s.plan_id
    WHERE s.org_id = v_org;
    IF v_plan_id IS NULL THEN
        SELECT pl.id, pl.amount_kobo INTO v_plan_id, v_plan_amount
        FROM platform_plans pl
        WHERE pl.code = 'syntropy-monthly' AND pl.active
        ORDER BY pl.created_at
        LIMIT 1;
    END IF;

    IF p_event = 'charge.success' THEN
        IF p_amount IS NOT NULL AND v_plan_amount IS NOT NULL AND p_amount = v_plan_amount THEN
            PERFORM syntropy_platform_put_invoice(v_org, p_reference, p_invoice, p_amount, 'success', COALESCE(p_event_at, now()), p_raw_sha);
            UPDATE org_subscriptions SET
                status = 'active',
                plan_id = COALESCE(plan_id, v_plan_id),
                paystack_customer_code = COALESCE(NULLIF(p_customer, ''), paystack_customer_code),
                past_due_until = NULL,
                updated_at = now()
            WHERE org_id = v_org;
            RETURN 'applied';
        END IF;
        IF p_amount IS NOT NULL THEN
            PERFORM syntropy_platform_put_invoice(v_org, p_reference, p_invoice, p_amount, 'failed', NULL, p_raw_sha);
        END IF;
        RETURN 'amount_mismatch';
    ELSIF p_event = 'subscription.create' THEN
        UPDATE org_subscriptions SET
            paystack_subscription_code = COALESCE(NULLIF(p_subscription, ''), paystack_subscription_code),
            paystack_customer_code = COALESCE(NULLIF(p_customer, ''), paystack_customer_code),
            current_period_end = COALESCE(p_period_end, current_period_end),
            plan_id = COALESCE(plan_id, v_plan_id),
            updated_at = now()
        WHERE org_id = v_org;
        IF v_plan_amount IS NOT NULL AND EXISTS (
            SELECT 1 FROM platform_invoices i
            WHERE i.org_id = v_org AND i.status = 'success' AND i.amount_kobo = v_plan_amount
        ) THEN
            UPDATE org_subscriptions SET status = 'active', past_due_until = NULL, updated_at = now()
            WHERE org_id = v_org;
        END IF;
        RETURN 'applied';
    ELSIF p_event = 'subscription.disable' THEN
        IF NOT EXISTS (
            SELECT 1 FROM platform_invoices i
            WHERE i.org_id = v_org
              AND i.status = 'success'
              AND i.paid_at IS NOT NULL
              AND i.paid_at > COALESCE(p_event_at, now())
        ) THEN
            UPDATE org_subscriptions SET status = 'suspended', updated_at = now()
            WHERE org_id = v_org;
        END IF;
        RETURN 'applied';
    ELSIF p_event = 'subscription.not_renew' THEN
        UPDATE org_subscriptions SET cancel_at_period_end = true, updated_at = now()
        WHERE org_id = v_org;
        RETURN 'applied';
    ELSIF p_event = 'invoice.payment_failed' THEN
        PERFORM syntropy_platform_put_invoice(v_org, p_reference, p_invoice, p_amount, 'failed', NULL, p_raw_sha);
        UPDATE org_subscriptions SET
            status = 'past_due',
            past_due_until = now() + make_interval(days => GREATEST(COALESCE(p_past_due_days, 7), 1)),
            updated_at = now()
        WHERE org_id = v_org;
        RETURN 'applied';
    ELSIF p_event = 'invoice.create' THEN
        PERFORM syntropy_platform_put_invoice(v_org, p_reference, p_invoice, p_amount, 'pending', NULL, p_raw_sha);
        RETURN 'applied';
    ELSIF p_event = 'invoice.update' THEN
        PERFORM syntropy_platform_put_invoice(
            v_org, p_reference, p_invoice, p_amount,
            COALESCE(NULLIF(p_invoice_status, ''), 'pending'), NULL, p_raw_sha
        );
        RETURN 'applied';
    END IF;
    RETURN 'recorded';
END $$;

-- Across orgs, and the worker has no tenant GUC. Operator rows are skipped.
-- Status in the WHERE is the guard against two workers double-applying.
CREATE OR REPLACE FUNCTION syntropy_platform_sweep_subscriptions(p_past_due_days integer)
RETURNS TABLE(trial_to_past_due integer, past_due_to_suspended integer)
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    n_trial integer;
    n_due integer;
BEGIN
    UPDATE org_subscriptions SET
        status = 'past_due',
        past_due_until = now() + make_interval(days => GREATEST(COALESCE(p_past_due_days, 7), 1)),
        updated_at = now()
    WHERE status = 'trialing'
      AND trial_ends_at < now()
      AND paystack_subscription_code IS NULL
      AND billing_source IS DISTINCT FROM 'operator';
    GET DIAGNOSTICS n_trial = ROW_COUNT;

    UPDATE org_subscriptions SET
        status = 'suspended',
        updated_at = now()
    WHERE status = 'past_due'
      AND past_due_until < now()
      AND billing_source IS DISTINCT FROM 'operator';
    GET DIAGNOSTICS n_due = ROW_COUNT;

    trial_to_past_due := n_trial;
    past_due_to_suspended := n_due;
    RETURN NEXT;
END $$;

CREATE OR REPLACE FUNCTION syntropy_platform_backfill_subscriptions()
RETURNS integer
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    n integer;
BEGIN
    INSERT INTO org_subscriptions (org_id, status, billing_source)
    SELECT o.id, 'active', 'operator'
    FROM organizations o
    WHERE NOT EXISTS (
        SELECT 1 FROM org_subscriptions s WHERE s.org_id = o.id
    );
    GET DIAGNOSTICS n = ROW_COUNT;
    RETURN n;
END $$;

-- Writes platform_plans. syntropy_app may only SELECT active plans.
-- Does not replace an amount that was already stored.
CREATE OR REPLACE FUNCTION syntropy_platform_store_plan(p_amount bigint, p_paystack_code text)
RETURNS TABLE(id uuid, amount_kobo bigint, paystack_plan_code text, max_sites integer, max_routers integer)
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
#variable_conflict use_column
BEGIN
    IF p_amount IS NULL OR p_amount <= 0 OR p_paystack_code IS NULL OR btrim(p_paystack_code) = '' THEN
        RAISE EXCEPTION 'plan not configured' USING ERRCODE = '22023';
    END IF;
    INSERT INTO platform_plans (code, interval, amount_kobo, max_sites, max_routers, paystack_plan_code, active)
    VALUES ('syntropy-monthly', 'monthly', p_amount, 1, 2, p_paystack_code, true)
    ON CONFLICT (code) DO NOTHING;
    UPDATE platform_plans SET
        amount_kobo = p_amount,
        paystack_plan_code = p_paystack_code
    WHERE code = 'syntropy-monthly' AND amount_kobo IS NULL;
    RETURN QUERY
    SELECT pl.id, pl.amount_kobo, pl.paystack_plan_code, pl.max_sites, pl.max_routers
    FROM platform_plans pl
    WHERE pl.code = 'syntropy-monthly';
END $$;

REVOKE ALL ON FUNCTION syntropy_platform_put_invoice(uuid, text, text, bigint, text, timestamptz, bytea) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_platform_apply_webhook(text, text, uuid, bigint, text, text, text, text, timestamptz, timestamptz, bytea, integer, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_platform_sweep_subscriptions(integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_platform_backfill_subscriptions() FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_platform_store_plan(bigint, text) FROM PUBLIC;

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
        GRANT EXECUTE ON FUNCTION syntropy_platform_apply_webhook(text, text, uuid, bigint, text, text, text, text, timestamptz, timestamptz, bytea, integer, text) TO syntropy_app;
        GRANT EXECUTE ON FUNCTION syntropy_platform_sweep_subscriptions(integer) TO syntropy_app;
        GRANT EXECUTE ON FUNCTION syntropy_platform_backfill_subscriptions() TO syntropy_app;
        GRANT EXECUTE ON FUNCTION syntropy_platform_store_plan(bigint, text) TO syntropy_app;
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_worker') THEN
        GRANT EXECUTE ON FUNCTION syntropy_platform_sweep_subscriptions(integer) TO syntropy_worker;
        GRANT EXECUTE ON FUNCTION syntropy_platform_backfill_subscriptions() TO syntropy_worker;
    END IF;
END $$;

ALTER TABLE platform_plans ENABLE ROW LEVEL SECURITY;
CREATE POLICY syntropy_platform_plans_read ON platform_plans
    FOR SELECT TO syntropy_app
    USING (active = true);

ALTER TABLE org_subscriptions ENABLE ROW LEVEL SECURITY;
CREATE POLICY syntropy_org ON org_subscriptions
    TO syntropy_app
    USING (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid);

ALTER TABLE platform_invoices ENABLE ROW LEVEL SECURITY;
CREATE POLICY syntropy_org ON platform_invoices
    TO syntropy_app
    USING (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid);

ALTER TABLE platform_webhook_events ENABLE ROW LEVEL SECURITY;
CREATE POLICY syntropy_org ON platform_webhook_events
    TO syntropy_app
    USING (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid);

REVOKE ALL ON TABLE platform_plans, org_subscriptions, platform_invoices, platform_webhook_events FROM PUBLIC;

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
        GRANT SELECT ON TABLE platform_plans TO syntropy_app;
        GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE org_subscriptions, platform_invoices, platform_webhook_events TO syntropy_app;
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_radius') THEN
        REVOKE ALL ON TABLE platform_plans, org_subscriptions, platform_invoices, platform_webhook_events FROM syntropy_radius;
        REVOKE ALL ON FUNCTION syntropy_platform_put_invoice(uuid, text, text, bigint, text, timestamptz, bytea) FROM syntropy_radius;
        REVOKE ALL ON FUNCTION syntropy_platform_apply_webhook(text, text, uuid, bigint, text, text, text, text, timestamptz, timestamptz, bytea, integer, text) FROM syntropy_radius;
        REVOKE ALL ON FUNCTION syntropy_platform_sweep_subscriptions(integer) FROM syntropy_radius;
        REVOKE ALL ON FUNCTION syntropy_platform_backfill_subscriptions() FROM syntropy_radius;
        REVOKE ALL ON FUNCTION syntropy_platform_store_plan(bigint, text) FROM syntropy_radius;
    END IF;
END $$;
