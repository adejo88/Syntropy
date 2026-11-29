-- Phase 1 console ops: paginated email log, audit-chain verify for the
-- console, and a superadmin reset of another admin's MFA (not their own).

CREATE OR REPLACE FUNCTION platform_list_emails(p_status text, p_limit int, p_offset int)
RETURNS TABLE(id uuid, kind text, org_id uuid, to_email text, subject text, status text, attempts int,
              last_error text, created_at timestamptz, sent_at timestamptz, total bigint)
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
    PERFORM syntropy_platform_guard();
    RETURN QUERY
    SELECT e.id, e.kind, e.org_id, e.to_email, e.subject, e.status, e.attempts,
           e.last_error, e.created_at, e.sent_at, count(*) OVER ()
    FROM platform_emails e
    WHERE p_status IS NULL OR p_status = '' OR e.status = p_status
    ORDER BY e.created_at DESC
    LIMIT LEAST(GREATEST(COALESCE(p_limit, 50), 1), 200)
    OFFSET GREATEST(COALESCE(p_offset, 0), 0);
END $$;

-- Read-only wrap so the console can show chain status without EXECUTE on the
-- raw verifier (which is also used by the worker).
CREATE OR REPLACE FUNCTION platform_audit_chain_verify()
RETURNS TABLE(total bigint, broken bigint, first_broken uuid)
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
    PERFORM syntropy_platform_guard();
    RETURN QUERY SELECT v.total, v.broken, v.first_broken FROM audit_chain_verify() v;
END $$;

-- Superadmin-only (enforced in the API too). Clears pending or enrolled TOTP
-- so the target can sign in with a password and enrol again. Refuses self.
CREATE OR REPLACE FUNCTION syntropy_platform_reset_admin_mfa(p_actor uuid, p_user uuid)
RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_admin boolean;
    v_has_secret boolean;
BEGIN
    PERFORM syntropy_platform_guard();
    IF p_actor = p_user THEN
        RETURN 'self';
    END IF;
    SELECT is_platform_admin,
           (totp_ciphertext IS NOT NULL OR totp_enabled_at IS NOT NULL)
      INTO v_admin, v_has_secret
      FROM users WHERE id = p_user FOR UPDATE;
    IF NOT FOUND THEN
        RETURN 'not_found';
    END IF;
    IF NOT v_admin THEN
        RETURN 'not_admin';
    END IF;
    IF NOT v_has_secret THEN
        RETURN 'not_enrolled';
    END IF;
    UPDATE users
       SET totp_ciphertext = NULL, totp_dek = NULL, totp_key_id = NULL,
           totp_key_version = NULL, totp_enabled_at = NULL, totp_last_step = NULL
     WHERE id = p_user;
    PERFORM syntropy_platform_audit(NULL, p_actor, 'platform.mfa_reset', 'user', p_user, '{}'::jsonb);
    RETURN 'ok';
END $$;

DO $$
DECLARE
    f text;
BEGIN
    FOREACH f IN ARRAY ARRAY[
        'platform_list_emails(text, int, int)',
        'platform_audit_chain_verify()',
        'syntropy_platform_reset_admin_mfa(uuid, uuid)'
    ] LOOP
        EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC', f);
        IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
            EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO syntropy_app', f);
        END IF;
    END LOOP;
END $$;
