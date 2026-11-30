DROP FUNCTION IF EXISTS platform_list_directory();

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

REVOKE ALL ON FUNCTION platform_list_directory() FROM PUBLIC;

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
        GRANT EXECUTE ON FUNCTION platform_list_directory() TO syntropy_app;
    END IF;
END $$;
