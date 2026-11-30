-- FR-54/55: lock and unlock a user, issue a reset link, revoke sessions.
-- A lock sets status=disabled and revokes refresh tokens. Unlock only undoes a
-- platform lock (locked_at set), not another disable.
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS locked_at     timestamptz,
    ADD COLUMN IF NOT EXISTS locked_reason text,
    ADD COLUMN IF NOT EXISTS locked_by     uuid;

CREATE OR REPLACE FUNCTION syntropy_platform_lock_user(p_actor uuid, p_user uuid, p_reason text)
RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_status text;
    v_role text;
    v_revoked int;
BEGIN
    PERFORM syntropy_platform_guard();
    IF p_reason IS NULL OR length(btrim(p_reason)) NOT BETWEEN 3 AND 500 THEN
        RETURN 'invalid';
    END IF;
    IF p_actor = p_user THEN
        RETURN 'self';
    END IF;
    PERFORM pg_advisory_xact_lock(hashtext('syntropy_platform_admins'));
    SELECT status, CASE WHEN is_platform_admin THEN platform_role END INTO v_status, v_role
    FROM users WHERE id = p_user FOR UPDATE;
    IF NOT FOUND THEN
        RETURN 'not_found';
    END IF;
    IF v_status <> 'active' THEN
        RETURN 'not_active';
    END IF;
    IF v_role = 'superadmin' AND NOT EXISTS (
        SELECT 1 FROM users WHERE is_platform_admin AND platform_role = 'superadmin'
          AND status = 'active' AND id <> p_user) THEN
        RETURN 'last_superadmin';
    END IF;
    UPDATE users SET status = 'disabled', locked_at = now(), locked_reason = btrim(p_reason), locked_by = p_actor
    WHERE id = p_user;
    UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = p_user AND revoked_at IS NULL;
    GET DIAGNOSTICS v_revoked = ROW_COUNT;
    PERFORM syntropy_platform_audit(NULL, p_actor, 'platform.user_lock', 'user', p_user,
        jsonb_build_object('reason', btrim(p_reason), 'sessions_revoked', v_revoked));
    RETURN 'ok';
END $$;

CREATE OR REPLACE FUNCTION syntropy_platform_unlock_user(p_actor uuid, p_user uuid, p_reason text)
RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_locked timestamptz;
BEGIN
    PERFORM syntropy_platform_guard();
    IF p_reason IS NULL OR length(btrim(p_reason)) NOT BETWEEN 3 AND 500 THEN
        RETURN 'invalid';
    END IF;
    SELECT locked_at INTO v_locked FROM users WHERE id = p_user FOR UPDATE;
    IF NOT FOUND THEN
        RETURN 'not_found';
    END IF;
    IF v_locked IS NULL THEN
        RETURN 'not_locked';
    END IF;
    UPDATE users SET status = 'active', locked_at = NULL, locked_reason = NULL, locked_by = NULL WHERE id = p_user;
    PERFORM syntropy_platform_audit(NULL, p_actor, 'platform.user_unlock', 'user', p_user,
        jsonb_build_object('reason', btrim(p_reason)));
    RETURN 'ok';
END $$;

CREATE OR REPLACE FUNCTION syntropy_platform_revoke_sessions(p_actor uuid, p_user uuid)
RETURNS int
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_revoked int;
BEGIN
    PERFORM syntropy_platform_guard();
    IF NOT EXISTS (SELECT 1 FROM users WHERE id = p_user) THEN
        RETURN -1;
    END IF;
    UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = p_user AND revoked_at IS NULL;
    GET DIAGNOSTICS v_revoked = ROW_COUNT;
    PERFORM syntropy_platform_audit(NULL, p_actor, 'platform.user_sessions_revoke', 'user', p_user,
        jsonb_build_object('sessions_revoked', v_revoked));
    RETURN v_revoked;
END $$;

-- The old password keeps working until the link is used (FR-55).
-- A platform admin is never a target: an on-screen link for another admin's
-- account would let one admin take over another (MFA is optional). Platform
-- admins recover through the seed setup link or cmd/provision-admin.
CREATE OR REPLACE FUNCTION syntropy_platform_issue_reset(
    p_actor uuid, p_user uuid, p_token_hash bytea, p_expires timestamptz,
    p_email_subject text, p_email_body text)
RETURNS TABLE(outcome text, email_id uuid)
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_email text;
    v_status text;
    v_mail uuid;
    v_admin boolean;
BEGIN
    PERFORM syntropy_platform_guard();
    SELECT u.email, u.status, u.is_platform_admin INTO v_email, v_status, v_admin FROM users u WHERE u.id = p_user FOR UPDATE;
    IF NOT FOUND THEN
        RETURN QUERY SELECT 'not_found'::text, NULL::uuid;
        RETURN;
    END IF;
    IF v_admin THEN
        PERFORM syntropy_platform_audit(NULL, p_actor, 'platform.user_password_reset_refused', 'user', p_user,
            jsonb_build_object('reason', 'platform_admin_target'));
        RETURN QUERY SELECT 'platform_admin'::text, NULL::uuid;
        RETURN;
    END IF;
    IF v_status <> 'active' THEN
        RETURN QUERY SELECT 'not_active'::text, NULL::uuid;
        RETURN;
    END IF;
    UPDATE users SET setup_token_hash = p_token_hash, setup_token_expires_at = p_expires WHERE id = p_user;
    IF p_email_body IS NOT NULL THEN
        INSERT INTO platform_emails (kind, user_id, to_email, subject, body_text, template, created_by)
        VALUES ('password_reset', p_user, v_email, p_email_subject, p_email_body, 'password_reset.v1', p_actor)
        RETURNING id INTO v_mail;
    END IF;
    PERFORM syntropy_platform_audit(NULL, p_actor, 'platform.user_password_reset_issued', 'user', p_user,
        jsonb_build_object('delivery', CASE WHEN v_mail IS NULL THEN 'console_link' ELSE 'resend' END,
                           'email_id', v_mail, 'expires_at', p_expires));
    RETURN QUERY SELECT 'ok'::text, v_mail;
END $$;

DO $$
DECLARE
    f text;
BEGIN
    FOREACH f IN ARRAY ARRAY[
        'syntropy_platform_lock_user(uuid, uuid, text)',
        'syntropy_platform_unlock_user(uuid, uuid, text)',
        'syntropy_platform_revoke_sessions(uuid, uuid)',
        'syntropy_platform_issue_reset(uuid, uuid, bytea, timestamptz, text, text)'
    ] LOOP
        EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC', f);
        IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
            EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO syntropy_app', f);
        END IF;
    END LOOP;
END $$;
