-- Plan writes go through SECURITY DEFINER functions. syntropy_app keeps
-- SELECT only on platform_plans (000061), so a direct INSERT/UPDATE/DELETE
-- from the API is refused; every change is validated here and audited.
--
-- The unbilled operator plan lets the console create organizations while
-- platform billing is off (SYNTROPY_PLATFORM_BILLING=0): 1 site, 2 routers,
-- amount NULL (never offered at checkout, which requires a price).

INSERT INTO platform_plans (code, interval, amount_kobo, currency, max_sites, max_routers, active)
VALUES ('operator', 'monthly', NULL, 'NGN', 1, 2, true)
ON CONFLICT (code) DO NOTHING;

-- A price is "in use" while any subscription that could be billed points at
-- the plan, or Paystack already holds a plan code for it.
CREATE OR REPLACE FUNCTION syntropy_platform_plan_in_use(p_plan uuid) RETURNS boolean
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
    SELECT EXISTS (SELECT 1 FROM org_subscriptions WHERE plan_id = p_plan)
        OR EXISTS (SELECT 1 FROM platform_checkouts WHERE plan_id = p_plan)
$$;

CREATE OR REPLACE FUNCTION syntropy_platform_create_plan(
    p_actor uuid, p_code text, p_amount bigint, p_max_sites int, p_max_routers int, p_active boolean)
RETURNS TABLE(id uuid, code text, "interval" text, amount_kobo bigint, currency text,
              max_sites int, max_routers int, active boolean, created_at timestamptz)
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
#variable_conflict use_column
DECLARE
    v_id uuid;
    v_code text := lower(btrim(coalesce(p_code, '')));
BEGIN
    PERFORM syntropy_platform_guard();
    IF v_code !~ '^[a-z0-9][a-z0-9-]{1,47}$'
       OR (p_amount IS NOT NULL AND (p_amount <= 0 OR p_amount > 10000000000))
       OR p_max_sites IS NULL OR p_max_sites < 1 OR p_max_sites > 10000
       OR p_max_routers IS NULL OR p_max_routers < 1 OR p_max_routers > 100000 THEN
        RAISE EXCEPTION 'invalid plan' USING ERRCODE = '22023';
    END IF;
    INSERT INTO platform_plans (code, interval, amount_kobo, currency, max_sites, max_routers, active)
    VALUES (v_code, 'monthly', p_amount, 'NGN', p_max_sites, p_max_routers, coalesce(p_active, true))
    RETURNING platform_plans.id INTO v_id;
    PERFORM syntropy_platform_audit(NULL, p_actor, 'platform.plan_create', 'platform_plan', v_id,
        jsonb_build_object('code', v_code, 'amount_kobo', p_amount, 'max_sites', p_max_sites,
                           'max_routers', p_max_routers, 'active', coalesce(p_active, true)));
    RETURN QUERY SELECT pl.id, pl.code, pl.interval, pl.amount_kobo, pl.currency,
                        pl.max_sites, pl.max_routers, pl.active, pl.created_at
                 FROM platform_plans pl WHERE pl.id = v_id;
END $$;

-- NULL arguments keep the current value. A price change on a plan that is in
-- use is refused: create a new plan and move subscribers instead, so nobody
-- is silently re-priced and MRR history stays honest.
CREATE OR REPLACE FUNCTION syntropy_platform_update_plan(
    p_actor uuid, p_plan uuid, p_amount bigint, p_max_sites int, p_max_routers int, p_active boolean)
RETURNS TABLE(id uuid, code text, "interval" text, amount_kobo bigint, currency text,
              max_sites int, max_routers int, active boolean, created_at timestamptz)
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
#variable_conflict use_column
DECLARE
    v_old platform_plans%ROWTYPE;
BEGIN
    PERFORM syntropy_platform_guard();
    SELECT * INTO v_old FROM platform_plans pl WHERE pl.id = p_plan FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'plan not found' USING ERRCODE = 'P0002';
    END IF;
    IF (p_amount IS NOT NULL AND (p_amount <= 0 OR p_amount > 10000000000))
       OR (p_max_sites IS NOT NULL AND (p_max_sites < 1 OR p_max_sites > 10000))
       OR (p_max_routers IS NOT NULL AND (p_max_routers < 1 OR p_max_routers > 100000)) THEN
        RAISE EXCEPTION 'invalid plan' USING ERRCODE = '22023';
    END IF;
    IF p_amount IS NOT NULL AND p_amount IS DISTINCT FROM v_old.amount_kobo
       AND (syntropy_platform_plan_in_use(p_plan) OR v_old.paystack_plan_code IS NOT NULL) THEN
        RAISE EXCEPTION 'plan in use' USING ERRCODE = 'P0001';
    END IF;
    UPDATE platform_plans SET
        amount_kobo = coalesce(p_amount, amount_kobo),
        max_sites = coalesce(p_max_sites, max_sites),
        max_routers = coalesce(p_max_routers, max_routers),
        active = coalesce(p_active, active)
    WHERE platform_plans.id = p_plan;
    PERFORM syntropy_platform_audit(NULL, p_actor, 'platform.plan_update', 'platform_plan', p_plan,
        jsonb_build_object(
            'code', v_old.code,
            'before', jsonb_build_object('amount_kobo', v_old.amount_kobo, 'max_sites', v_old.max_sites,
                                         'max_routers', v_old.max_routers, 'active', v_old.active),
            'after', jsonb_build_object('amount_kobo', coalesce(p_amount, v_old.amount_kobo),
                                        'max_sites', coalesce(p_max_sites, v_old.max_sites),
                                        'max_routers', coalesce(p_max_routers, v_old.max_routers),
                                        'active', coalesce(p_active, v_old.active))));
    RETURN QUERY SELECT pl.id, pl.code, pl.interval, pl.amount_kobo, pl.currency,
                        pl.max_sites, pl.max_routers, pl.active, pl.created_at
                 FROM platform_plans pl WHERE pl.id = p_plan;
END $$;

CREATE OR REPLACE FUNCTION syntropy_platform_delete_plan(p_actor uuid, p_plan uuid)
RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_code text;
BEGIN
    PERFORM syntropy_platform_guard();
    SELECT pl.code INTO v_code FROM platform_plans pl WHERE pl.id = p_plan FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'plan not found' USING ERRCODE = 'P0002';
    END IF;
    IF v_code = 'operator' THEN
        RAISE EXCEPTION 'plan protected' USING ERRCODE = 'P0001';
    END IF;
    IF syntropy_platform_plan_in_use(p_plan) THEN
        RAISE EXCEPTION 'plan in use' USING ERRCODE = 'P0001';
    END IF;
    DELETE FROM platform_plans WHERE id = p_plan;
    PERFORM syntropy_platform_audit(NULL, p_actor, 'platform.plan_delete', 'platform_plan', p_plan,
        jsonb_build_object('code', v_code));
END $$;

DO $$
DECLARE
    f text;
BEGIN
    FOREACH f IN ARRAY ARRAY[
        'syntropy_platform_plan_in_use(uuid)',
        'syntropy_platform_create_plan(uuid, text, bigint, int, int, boolean)',
        'syntropy_platform_update_plan(uuid, uuid, bigint, int, int, boolean)',
        'syntropy_platform_delete_plan(uuid, uuid)'
    ] LOOP
        EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC', f);
        IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
            EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO syntropy_app', f);
        END IF;
    END LOOP;
END $$;

-- 000061 granted SELECT only, but 000029's default privileges also gave the
-- app role write access. Plans are now written only by the definers above.
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
        REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON TABLE platform_plans FROM syntropy_app;
    END IF;
END $$;
