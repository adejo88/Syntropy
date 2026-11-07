-- The platform console lists every company. org_subscriptions RLS only
-- matches syntropy.org_id, which on these routes is the administrator's
-- home org, not the row being read. These definers run only when the
-- platform GUC is on and return no Paystack identifiers.

CREATE OR REPLACE FUNCTION platform_list_directory()
RETURNS TABLE(
    id uuid,
    name text,
    status text,
    created_at timestamptz,
    subscription_status text
)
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
    SELECT o.id, o.name::text, o.status::text, o.created_at, s.status::text
    FROM organizations o
    LEFT JOIN org_subscriptions s ON s.org_id = o.id
    ORDER BY o.created_at;
END $$;

CREATE OR REPLACE FUNCTION platform_read_org_subscription(p_org uuid)
RETURNS TABLE(
    status text,
    billing_source text,
    trial_ends_at timestamptz,
    past_due_until timestamptz,
    amount_kobo bigint
)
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
    SELECT s.status::text, s.billing_source::text, s.trial_ends_at, s.past_due_until,
           COALESCE(
               (SELECT pl.amount_kobo FROM platform_plans pl WHERE pl.id = s.plan_id),
               (SELECT pl.amount_kobo FROM platform_plans pl
                 WHERE pl.code = 'syntropy-monthly' AND pl.active
                 ORDER BY pl.created_at LIMIT 1)
           )
    FROM org_subscriptions s
    WHERE s.org_id = p_org;
END $$;

CREATE OR REPLACE FUNCTION platform_list_plans()
RETURNS TABLE(
    id uuid,
    code text,
    plan_interval text,
    amount_kobo bigint,
    currency text,
    max_sites integer,
    max_routers integer,
    active boolean
)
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
    SELECT pl.id, pl.code, pl."interval"::text, pl.amount_kobo, pl.currency::text,
           pl.max_sites, pl.max_routers, pl.active
    FROM platform_plans pl
    WHERE pl.active AND pl."interval" = 'monthly'
    ORDER BY pl.created_at;
END $$;

REVOKE ALL ON FUNCTION platform_list_directory() FROM PUBLIC;
REVOKE ALL ON FUNCTION platform_read_org_subscription(uuid) FROM PUBLIC;
REVOKE ALL ON FUNCTION platform_list_plans() FROM PUBLIC;

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
        GRANT EXECUTE ON FUNCTION platform_list_directory() TO syntropy_app;
        GRANT EXECUTE ON FUNCTION platform_read_org_subscription(uuid) TO syntropy_app;
        GRANT EXECUTE ON FUNCTION platform_list_plans() TO syntropy_app;
    END IF;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_radius') THEN
        REVOKE ALL ON FUNCTION platform_list_directory() FROM syntropy_radius;
        REVOKE ALL ON FUNCTION platform_read_org_subscription(uuid) FROM syntropy_radius;
        REVOKE ALL ON FUNCTION platform_list_plans() FROM syntropy_radius;
    END IF;
END $$;
