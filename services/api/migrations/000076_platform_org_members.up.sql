-- Member list for the console owner-transfer picker (FR-44). Read only.
CREATE OR REPLACE FUNCTION platform_org_members(p_org uuid)
RETURNS TABLE(user_id uuid, email text, display_name text, role text, status text, user_status text)
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
    PERFORM syntropy_platform_guard();
    RETURN QUERY
    SELECT m.user_id, u.email::text, u.display_name::text, m.role::text, m.status::text, u.status::text
    FROM org_members m JOIN users u ON u.id = m.user_id
    WHERE m.org_id = p_org
    ORDER BY (m.role = 'owner') DESC, u.email
    LIMIT 500;
END $$;

REVOKE ALL ON FUNCTION platform_org_members(uuid) FROM PUBLIC;
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
        GRANT EXECUTE ON FUNCTION platform_org_members(uuid) TO syntropy_app;
    END IF;
END $$;
