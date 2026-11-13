-- Tenant team invites can queue a one-time set-password email on the same
-- Resend path as owner invites. The worker clears body_text after the
-- provider accepts the message, so the link is not kept at rest.
-- The queue function is org-scoped (actor must be an active owner or admin)
-- and does not require the platform-admin GUC.

ALTER TABLE platform_emails DROP CONSTRAINT IF EXISTS platform_emails_kind_check;
ALTER TABLE platform_emails ADD CONSTRAINT platform_emails_kind_check
    CHECK (kind IN ('owner_invite', 'password_reset', 'member_invite'));

CREATE OR REPLACE FUNCTION syntropy_queue_member_invite(
    p_org uuid, p_actor uuid, p_user uuid, p_to text,
    p_subject text, p_body text)
RETURNS uuid
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_mail uuid;
    v_role text;
BEGIN
    IF p_org IS NULL OR p_actor IS NULL OR p_user IS NULL
       OR length(btrim(COALESCE(p_to, ''))) < 3
       OR length(btrim(COALESCE(p_subject, ''))) < 3
       OR p_body IS NULL OR length(p_body) < 8 THEN
        RAISE EXCEPTION 'invalid member invite email' USING ERRCODE = '22023';
    END IF;
    SELECT m.role::text INTO v_role
    FROM org_members m
    WHERE m.org_id = p_org AND m.user_id = p_actor AND m.status = 'active'
    FOR SHARE;
    IF v_role IS NULL OR v_role NOT IN ('owner', 'admin') THEN
        RAISE EXCEPTION 'forbidden' USING ERRCODE = '42501';
    END IF;
    INSERT INTO platform_emails (kind, org_id, user_id, to_email, subject, body_text, template, created_by)
    VALUES ('member_invite', p_org, p_user, p_to, p_subject, p_body, 'member_invite.v1', p_actor)
    RETURNING id INTO v_mail;
    RETURN v_mail;
END $$;

DO $$
BEGIN
    REVOKE ALL ON FUNCTION syntropy_queue_member_invite(uuid, uuid, uuid, text, text, text) FROM PUBLIC;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
        GRANT EXECUTE ON FUNCTION syntropy_queue_member_invite(uuid, uuid, uuid, text, text, text) TO syntropy_app;
    END IF;
END $$;
