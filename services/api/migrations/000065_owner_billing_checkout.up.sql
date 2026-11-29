-- Owner checkout for Syntropy's fee. Operator rows stay untouched until a
-- checkout reference matches a successful charge. Guest books are not used.

ALTER TABLE org_subscriptions
    ADD COLUMN IF NOT EXISTS paystack_email_token text;

CREATE TABLE platform_checkouts (
    id                          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id                      uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    plan_id                     uuid NOT NULL REFERENCES platform_plans(id),
    reference                   text NOT NULL UNIQUE,
    amount_kobo                 bigint NOT NULL CHECK (amount_kobo > 0),
    status                      text NOT NULL CHECK (status IN ('pending', 'paid', 'expired')),
    authorization_url           text NOT NULL DEFAULT '',
    replaces_subscription_code  text,
    replaces_email_token        text,
    incoming_subscription_code  text,
    incoming_email_token        text,
    replace_finished_at         timestamptz,
    created_at                  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_platform_checkouts_org
    ON platform_checkouts (org_id, created_at DESC);

ALTER TABLE platform_checkouts ENABLE ROW LEVEL SECURITY;
CREATE POLICY syntropy_org ON platform_checkouts
    TO syntropy_app
    USING (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid);

REVOKE ALL ON TABLE platform_checkouts FROM PUBLIC;

-- ok | suspended | past_due | cap_sites | cap_routers
-- Operator billing and a missing row do not limit the company.
CREATE OR REPLACE FUNCTION syntropy_subscription_gate(p_org uuid, p_action text)
RETURNS text
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_status text;
    v_source text;
    v_sites integer;
    v_routers integer;
    n integer;
BEGIN
    IF p_org IS NULL OR p_action NOT IN ('sell', 'site', 'router') THEN
        RETURN 'ok';
    END IF;
    SELECT s.status, s.billing_source, pl.max_sites, pl.max_routers
      INTO v_status, v_source, v_sites, v_routers
    FROM org_subscriptions s
    LEFT JOIN platform_plans pl ON pl.id = s.plan_id
    WHERE s.org_id = p_org;
    IF NOT FOUND OR v_source IS NULL OR v_source = 'operator' THEN
        RETURN 'ok';
    END IF;
    IF v_status IN ('suspended', 'pending') THEN
        RETURN 'suspended';
    END IF;
    IF p_action = 'sell' THEN
        RETURN 'ok';
    END IF;
    IF v_status = 'past_due' THEN
        RETURN 'past_due';
    END IF;
    IF p_action = 'site' AND v_sites IS NOT NULL THEN
        SELECT count(*)::integer INTO n FROM sites WHERE org_id = p_org;
        IF n >= v_sites THEN
            RETURN 'cap_sites';
        END IF;
    ELSIF p_action = 'router' AND v_routers IS NOT NULL THEN
        SELECT count(*)::integer INTO n FROM routers WHERE org_id = p_org;
        IF n >= v_routers THEN
            RETURN 'cap_routers';
        END IF;
    END IF;
    RETURN 'ok';
END $$;

CREATE OR REPLACE FUNCTION syntropy_platform_bind_plan_code(p_plan uuid, p_code text)
RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v text;
BEGIN
    IF p_plan IS NULL OR p_code IS NULL OR btrim(p_code) = '' THEN
        RAISE EXCEPTION 'plan code required' USING ERRCODE = '22023';
    END IF;
    UPDATE platform_plans
    SET paystack_plan_code = btrim(p_code)
    WHERE id = p_plan
      AND (paystack_plan_code IS NULL OR btrim(paystack_plan_code) = '');
    SELECT paystack_plan_code INTO v FROM platform_plans WHERE id = p_plan;
    RETURN v;
END $$;

CREATE OR REPLACE FUNCTION syntropy_platform_mark_replaced(p_org uuid, p_code text)
RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
    IF p_org IS NULL OR p_code IS NULL OR btrim(p_code) = '' THEN
        RETURN;
    END IF;
    UPDATE platform_checkouts
    SET replace_finished_at = now()
    WHERE org_id = p_org
      AND replaces_subscription_code = p_code
      AND replace_finished_at IS NULL;
END $$;

-- Same events as syntropy_platform_apply_webhook, plus a checkout charge that
-- may move an operator company onto Paystack. A disable for a replaced
-- subscription does not suspend the company.
CREATE OR REPLACE FUNCTION syntropy_platform_apply_webhook_v2(
    p_key text,
    p_event text,
    p_org uuid,
    p_amount bigint,
    p_reference text,
    p_invoice text,
    p_customer text,
    p_subscription text,
    p_email_token text,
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
    v_source text;
    v_plan_id uuid;
    v_plan_amount bigint;
    v_inserted integer;
    v_checkout_id uuid;
    v_checkout_org uuid;
    v_checkout_plan uuid;
    v_checkout_amount bigint;
    v_replace_code text;
    v_replace_token text;
    v_incoming_sub text;
    v_incoming_token text;
    v_current_sub text;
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
    IF p_reference IS NOT NULL AND p_reference <> '' THEN
        SELECT c.id, c.org_id, c.plan_id, c.amount_kobo, c.replaces_subscription_code,
               c.replaces_email_token, c.incoming_subscription_code, c.incoming_email_token
          INTO v_checkout_id, v_checkout_org, v_checkout_plan, v_checkout_amount,
               v_replace_code, v_replace_token, v_incoming_sub, v_incoming_token
        FROM platform_checkouts c
        WHERE c.reference = p_reference
          AND c.status IN ('pending', 'expired')
        LIMIT 1;
    END IF;
    IF v_org IS NULL THEN
        v_org := v_checkout_org;
    ELSIF v_checkout_org IS NOT NULL AND v_checkout_org <> v_org THEN
        v_checkout_id := NULL;
    END IF;
    IF v_org IS NOT NULL AND NOT EXISTS (SELECT 1 FROM organizations o WHERE o.id = v_org) THEN
        v_org := NULL;
    END IF;

    INSERT INTO platform_webhook_events (provider_event_key, event_name, org_id)
    VALUES (p_key, p_event, v_org)
    ON CONFLICT (provider_event_key) DO NOTHING;
    GET DIAGNOSTICS v_inserted = ROW_COUNT;
    IF v_inserted = 0 THEN
        RETURN json_build_object('outcome', 'duplicate', 'org_id', v_org)::text;
    END IF;

    IF p_event NOT IN (
        'charge.success', 'subscription.create', 'subscription.disable',
        'subscription.not_renew', 'invoice.create', 'invoice.update', 'invoice.payment_failed'
    ) OR v_org IS NULL THEN
        RETURN json_build_object('outcome', 'recorded', 'org_id', v_org)::text;
    END IF;

    IF v_checkout_id IS NOT NULL AND p_event = 'charge.success' THEN
        IF p_amount IS NULL OR p_amount <> v_checkout_amount THEN
            IF p_amount IS NOT NULL THEN
                PERFORM syntropy_platform_put_invoice(v_org, p_reference, p_invoice, p_amount, 'failed', NULL, p_raw_sha);
            END IF;
            RETURN json_build_object('outcome', 'amount_mismatch', 'org_id', v_org)::text;
        END IF;
        INSERT INTO org_subscriptions (
            org_id, plan_id, status, billing_source,
            paystack_customer_code, paystack_subscription_code, paystack_email_token,
            cancel_at_period_end, past_due_until, updated_at
        ) VALUES (
            v_org, v_checkout_plan, 'active', 'paystack',
            NULLIF(p_customer, ''), NULLIF(v_incoming_sub, ''), NULLIF(v_incoming_token, ''),
            false, NULL, now()
        )
        ON CONFLICT (org_id) DO UPDATE SET
            plan_id = EXCLUDED.plan_id,
            status = 'active',
            billing_source = 'paystack',
            paystack_customer_code = COALESCE(EXCLUDED.paystack_customer_code, org_subscriptions.paystack_customer_code),
            paystack_subscription_code = COALESCE(EXCLUDED.paystack_subscription_code, org_subscriptions.paystack_subscription_code),
            paystack_email_token = COALESCE(EXCLUDED.paystack_email_token, org_subscriptions.paystack_email_token),
            past_due_until = NULL,
            cancel_at_period_end = false,
            updated_at = now();
        UPDATE platform_checkouts
        SET status = 'paid'
        WHERE id = v_checkout_id;
        PERFORM syntropy_platform_put_invoice(
            v_org, p_reference, p_invoice, p_amount, 'success', COALESCE(p_event_at, now()), p_raw_sha
        );
        IF COALESCE(v_replace_code, '') = '' OR COALESCE(v_replace_token, '') = '' THEN
            v_replace_code := NULL;
            v_replace_token := NULL;
        END IF;
        RETURN json_build_object(
            'outcome', 'applied',
            'org_id', v_org,
            'replace_code', v_replace_code,
            'replace_token', v_replace_token
        )::text;
    END IF;

    SELECT s.billing_source, s.paystack_subscription_code
      INTO v_source, v_current_sub
    FROM org_subscriptions s
    WHERE s.org_id = v_org;

    IF v_source IS NULL OR v_source = 'operator' THEN
        IF p_event = 'subscription.create' THEN
            UPDATE platform_checkouts
            SET incoming_subscription_code = COALESCE(NULLIF(p_subscription, ''), incoming_subscription_code),
                incoming_email_token = COALESCE(NULLIF(p_email_token, ''), incoming_email_token)
            WHERE id = (
                SELECT c.id
                FROM platform_checkouts c
                WHERE c.org_id = v_org
                  AND c.status IN ('pending', 'expired', 'paid')
                  AND c.created_at > now() - interval '2 days'
                ORDER BY c.created_at DESC
                LIMIT 1
            );
        END IF;
        RETURN json_build_object('outcome', 'recorded', 'org_id', v_org)::text;
    END IF;

    SELECT pl.id, pl.amount_kobo INTO v_plan_id, v_plan_amount
    FROM org_subscriptions s
    JOIN platform_plans pl ON pl.id = s.plan_id
    WHERE s.org_id = v_org;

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
            RETURN json_build_object('outcome', 'applied', 'org_id', v_org)::text;
        END IF;
        IF p_amount IS NOT NULL THEN
            PERFORM syntropy_platform_put_invoice(v_org, p_reference, p_invoice, p_amount, 'failed', NULL, p_raw_sha);
        END IF;
        RETURN json_build_object('outcome', 'amount_mismatch', 'org_id', v_org)::text;
    ELSIF p_event = 'subscription.create' THEN
        UPDATE org_subscriptions SET
            paystack_subscription_code = COALESCE(NULLIF(p_subscription, ''), paystack_subscription_code),
            paystack_customer_code = COALESCE(NULLIF(p_customer, ''), paystack_customer_code),
            paystack_email_token = COALESCE(NULLIF(p_email_token, ''), paystack_email_token),
            current_period_end = COALESCE(p_period_end, current_period_end),
            plan_id = COALESCE(plan_id, v_plan_id),
            updated_at = now()
        WHERE org_id = v_org AND billing_source = 'paystack';
        IF v_plan_amount IS NOT NULL AND EXISTS (
            SELECT 1 FROM platform_invoices i
            WHERE i.org_id = v_org AND i.status = 'success' AND i.amount_kobo = v_plan_amount
        ) THEN
            UPDATE org_subscriptions SET status = 'active', past_due_until = NULL, updated_at = now()
            WHERE org_id = v_org AND billing_source = 'paystack';
        END IF;
        RETURN json_build_object('outcome', 'applied', 'org_id', v_org)::text;
    ELSIF p_event = 'subscription.disable' THEN
        IF COALESCE(p_subscription, '') <> '' AND (
            (COALESCE(v_current_sub, '') <> '' AND v_current_sub <> p_subscription)
            OR EXISTS (
                SELECT 1 FROM platform_checkouts c
                WHERE c.org_id = v_org
                  AND c.status = 'paid'
                  AND c.replaces_subscription_code = p_subscription
            )
        ) THEN
            RETURN json_build_object('outcome', 'applied', 'org_id', v_org)::text;
        END IF;
        IF NOT EXISTS (
            SELECT 1 FROM platform_invoices i
            WHERE i.org_id = v_org
              AND i.status = 'success'
              AND i.paid_at IS NOT NULL
              AND i.paid_at > COALESCE(p_event_at, now())
        ) THEN
            UPDATE org_subscriptions SET status = 'suspended', updated_at = now()
            WHERE org_id = v_org AND billing_source = 'paystack';
        END IF;
        RETURN json_build_object('outcome', 'applied', 'org_id', v_org)::text;
    ELSIF p_event = 'subscription.not_renew' THEN
        IF COALESCE(p_subscription, '') <> '' AND COALESCE(v_current_sub, '') <> '' AND v_current_sub <> p_subscription THEN
            RETURN json_build_object('outcome', 'applied', 'org_id', v_org)::text;
        END IF;
        UPDATE org_subscriptions SET cancel_at_period_end = true, updated_at = now()
        WHERE org_id = v_org AND billing_source = 'paystack';
        RETURN json_build_object('outcome', 'applied', 'org_id', v_org)::text;
    ELSIF p_event = 'invoice.payment_failed' THEN
        PERFORM syntropy_platform_put_invoice(v_org, p_reference, p_invoice, p_amount, 'failed', NULL, p_raw_sha);
        UPDATE org_subscriptions SET
            status = 'past_due',
            past_due_until = now() + make_interval(days => GREATEST(COALESCE(p_past_due_days, 7), 1)),
            updated_at = now()
        WHERE org_id = v_org AND billing_source = 'paystack';
        RETURN json_build_object('outcome', 'applied', 'org_id', v_org)::text;
    ELSIF p_event = 'invoice.create' THEN
        PERFORM syntropy_platform_put_invoice(v_org, p_reference, p_invoice, p_amount, 'pending', NULL, p_raw_sha);
        RETURN json_build_object('outcome', 'applied', 'org_id', v_org)::text;
    ELSIF p_event = 'invoice.update' THEN
        PERFORM syntropy_platform_put_invoice(
            v_org, p_reference, p_invoice, p_amount,
            COALESCE(NULLIF(p_invoice_status, ''), 'pending'), NULL, p_raw_sha
        );
        RETURN json_build_object('outcome', 'applied', 'org_id', v_org)::text;
    END IF;
    RETURN json_build_object('outcome', 'recorded', 'org_id', v_org)::text;
END $$;

REVOKE ALL ON FUNCTION syntropy_subscription_gate(uuid, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_platform_bind_plan_code(uuid, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_platform_mark_replaced(uuid, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION syntropy_platform_apply_webhook_v2(text, text, uuid, bigint, text, text, text, text, text, timestamptz, timestamptz, bytea, integer, text) FROM PUBLIC;

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
        GRANT SELECT, INSERT, UPDATE ON TABLE platform_checkouts TO syntropy_app;
        GRANT EXECUTE ON FUNCTION syntropy_subscription_gate(uuid, text) TO syntropy_app;
        GRANT EXECUTE ON FUNCTION syntropy_platform_bind_plan_code(uuid, text) TO syntropy_app;
        GRANT EXECUTE ON FUNCTION syntropy_platform_mark_replaced(uuid, text) TO syntropy_app;
        GRANT EXECUTE ON FUNCTION syntropy_platform_apply_webhook_v2(text, text, uuid, bigint, text, text, text, text, text, timestamptz, timestamptz, bytea, integer, text) TO syntropy_app;
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_radius') THEN
        REVOKE ALL ON TABLE platform_checkouts FROM syntropy_radius;
        REVOKE ALL ON FUNCTION syntropy_subscription_gate(uuid, text) FROM syntropy_radius;
        REVOKE ALL ON FUNCTION syntropy_platform_bind_plan_code(uuid, text) FROM syntropy_radius;
        REVOKE ALL ON FUNCTION syntropy_platform_mark_replaced(uuid, text) FROM syntropy_radius;
        REVOKE ALL ON FUNCTION syntropy_platform_apply_webhook_v2(text, text, uuid, bigint, text, text, text, text, text, timestamptz, timestamptz, bytea, integer, text) FROM syntropy_radius;
    END IF;
END $$;
