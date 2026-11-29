-- Completing a set-password link is a public, token-authenticated action
-- and has no syntropy.org_id session. RLS on org_members would otherwise
-- hide the invited rows. This definer runs as the table owner so the
-- membership becomes active in the same transaction as the token consume.

CREATE OR REPLACE FUNCTION syntropy_activate_invited_memberships(p_user uuid)
RETURNS integer
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    n integer;
BEGIN
    IF p_user IS NULL THEN
        RETURN 0;
    END IF;
    UPDATE org_members
       SET status = 'active',
           joined_at = COALESCE(joined_at, NOW())
     WHERE user_id = p_user
       AND status = 'invited';
    GET DIAGNOSTICS n = ROW_COUNT;
    RETURN n;
END $$;

DO $$
BEGIN
    REVOKE ALL ON FUNCTION syntropy_activate_invited_memberships(uuid) FROM PUBLIC;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
        GRANT EXECUTE ON FUNCTION syntropy_activate_invited_memberships(uuid) TO syntropy_app;
    END IF;
END $$;
