-- Migration 000067: Expand platform_list_directory() to return subscription,
-- plan details, owner contact info, and site/router hardware footprint for the platform console.

DROP FUNCTION IF EXISTS platform_list_directory();

CREATE OR REPLACE FUNCTION platform_list_directory()
RETURNS TABLE(
    id uuid,
    name text,
    status text,
    created_at timestamptz,
    subscription_status text,
    billing_source text,
    trial_ends_at timestamptz,
    current_period_end timestamptz,
    plan_id uuid,
    plan_code text,
    amount_kobo bigint,
    currency text,
    max_sites integer,
    max_routers integer,
    owner_email text,
    owner_name text,
    sites_count integer,
    routers_count integer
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
    SELECT 
        o.id,
        o.name::text,
        o.status::text,
        o.created_at,
        COALESCE(s.status, 'none')::text AS subscription_status,
        COALESCE(s.billing_source, 'operator')::text AS billing_source,
        s.trial_ends_at,
        s.current_period_end,
        pl.id AS plan_id,
        pl.code::text AS plan_code,
        pl.amount_kobo,
        COALESCE(pl.currency, 'NGN')::text AS currency,
        pl.max_sites,
        pl.max_routers,
        (
            SELECT u.email::text
            FROM org_members om
            JOIN users u ON u.id = om.user_id
            WHERE om.org_id = o.id AND om.role = 'owner'
            ORDER BY om.joined_at ASC LIMIT 1
        ) AS owner_email,
        (
            SELECT COALESCE(u.display_name, '')::text
            FROM org_members om
            JOIN users u ON u.id = om.user_id
            WHERE om.org_id = o.id AND om.role = 'owner'
            ORDER BY om.joined_at ASC LIMIT 1
        ) AS owner_name,
        (SELECT count(*)::integer FROM sites WHERE org_id = o.id) AS sites_count,
        (SELECT count(*)::integer FROM routers WHERE org_id = o.id) AS routers_count
    FROM organizations o
    LEFT JOIN org_subscriptions s ON s.org_id = o.id
    LEFT JOIN platform_plans pl ON pl.id = s.plan_id
    ORDER BY o.created_at DESC;
END $$;

REVOKE ALL ON FUNCTION platform_list_directory() FROM PUBLIC;

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
        GRANT EXECUTE ON FUNCTION platform_list_directory() TO syntropy_app;
    END IF;
END $$;
