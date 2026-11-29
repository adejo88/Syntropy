-- FR-50: optional TOTP for platform admins. The secret is envelope-encrypted
-- with the api KMS key (AAD binds it to the user). totp_last_step stops a code
-- being replayed. Enrollment is pending until totp_enabled_at is set.
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS totp_ciphertext  bytea,
    ADD COLUMN IF NOT EXISTS totp_dek         bytea,
    ADD COLUMN IF NOT EXISTS totp_key_id      text,
    ADD COLUMN IF NOT EXISTS totp_key_version int,
    ADD COLUMN IF NOT EXISTS totp_enabled_at  timestamptz,
    ADD COLUMN IF NOT EXISTS totp_last_step   bigint;

CREATE OR REPLACE FUNCTION platform_list_admins()
RETURNS TABLE(user_id uuid, email text, display_name text, role text, status text,
              mfa_enrolled boolean, last_login_at timestamptz, created_at timestamptz)
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
    IF current_setting('syntropy.platform_admin', true) IS DISTINCT FROM 'on' THEN
        RAISE EXCEPTION 'platform admin required' USING ERRCODE = '42501';
    END IF;
    RETURN QUERY
    SELECT u.id, u.email::text, u.display_name::text, COALESCE(u.platform_role, 'support'), u.status::text,
           u.totp_enabled_at IS NOT NULL, u.last_login_at, u.created_at
    FROM users u WHERE u.is_platform_admin ORDER BY u.email;
END $$;
