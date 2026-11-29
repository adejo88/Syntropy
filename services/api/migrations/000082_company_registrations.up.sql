-- Company registration applications (public "Register your company" form).
--
-- A public application never creates a tenant. It lands here, the applicant
-- confirms their email (when the deployment sends mail), and a superadmin
-- approves it, which runs the existing console create-org + owner invite path.
--
-- Access:
--   * The public API (syntropy_app, no GUCs) only calls the two definer
--     functions syntropy_registration_submit / syntropy_registration_verify.
--   * The console reads and decides through platform_* / syntropy_platform_*
--     definers that require syntropy.platform_admin = 'on'.
--   * The worker only purges (syntropy_registration_purge).
--
-- Retention (see docs/ops/company-registrations.md):
--   * never-verified applications: deleted 30 days after submission;
--   * rejected applications: deleted 90 days after the decision;
--   * approved applications: contact phone, notes and "how heard" are
--     cleared 180 days after approval (the org and owner account remain).
-- Only the details needed to assess and contact the applicant are stored. The
-- client IP is kept as a salted SHA-256 for abuse correlation, never raw.

CREATE TABLE company_registrations (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    status             text NOT NULL CHECK (status IN ('pending_verification', 'pending_review', 'approved', 'rejected')),
    company_name       text NOT NULL CHECK (length(company_name) BETWEEN 2 AND 120),
    contact_name       text NOT NULL CHECK (length(contact_name) BETWEEN 2 AND 100),
    email              text NOT NULL CHECK (email = lower(email) AND length(email) BETWEEN 3 AND 254),
    phone_e164         text CHECK (phone_e164 IS NULL OR phone_e164 ~ '^\+234[789][01][0-9]{8}$'),
    state              text NOT NULL CHECK (length(state) BETWEEN 2 AND 40),
    city               text NOT NULL CHECK (length(city) BETWEEN 2 AND 80),
    business_type      text NOT NULL CHECK (length(business_type) BETWEEN 2 AND 40),
    expected_sites     text NOT NULL CHECK (length(expected_sites) BETWEEN 1 AND 10),
    expected_routers   text NOT NULL CHECK (length(expected_routers) BETWEEN 1 AND 10),
    heard_from         text CHECK (heard_from IS NULL OR length(heard_from) <= 40),
    notes              text CHECK (notes IS NULL OR length(notes) <= 1000),
    consent_version    text NOT NULL CHECK (length(consent_version) BETWEEN 1 AND 40),
    consented_at       timestamptz NOT NULL DEFAULT now(),
    marketing_opt_in   boolean NOT NULL DEFAULT false,
    email_verified_at  timestamptz,
    verify_token_hash  bytea,
    verify_expires_at  timestamptz,
    verify_sent_count  int NOT NULL DEFAULT 0,
    submit_ip_hash     bytea,
    reviewed_by        uuid REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at        timestamptz,
    reject_reason      text CHECK (reject_reason IS NULL OR length(reject_reason) <= 500),
    org_id             uuid REFERENCES organizations(id) ON DELETE SET NULL,
    plan_id            uuid,
    pii_scrubbed_at    timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now()
);

-- One open application per email: a resubmission rotates the verification
-- link instead of creating a duplicate row.
CREATE UNIQUE INDEX company_registrations_open_email
    ON company_registrations (email) WHERE status IN ('pending_verification', 'pending_review');
CREATE UNIQUE INDEX company_registrations_verify_token
    ON company_registrations (verify_token_hash) WHERE verify_token_hash IS NOT NULL;
CREATE INDEX company_registrations_status_created ON company_registrations (status, created_at DESC);

ALTER TABLE company_registrations ENABLE ROW LEVEL SECURITY;
CREATE POLICY syntropy_platform_admin ON company_registrations TO syntropy_app
    USING (current_setting('syntropy.platform_admin', true) = 'on');
REVOKE ALL ON company_registrations FROM PUBLIC;

ALTER TABLE platform_emails DROP CONSTRAINT IF EXISTS platform_emails_kind_check;
ALTER TABLE platform_emails ADD CONSTRAINT platform_emails_kind_check
    CHECK (kind IN ('owner_invite', 'password_reset', 'member_invite',
                    'registration_verify', 'registration_received',
                    'registration_rejected', 'registration_account_exists'));

-- Audit rows for anonymous applicants: platform scope (org NULL), system
-- actor, email only as a SHA-256 so the audit trail does not copy PII.
CREATE OR REPLACE FUNCTION syntropy_registration_audit(p_action text, p_id uuid, p_email text, p_extra jsonb)
RETURNS void
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
    INSERT INTO audit_logs (org_id, actor_type, action, entity_type, entity_id, metadata)
    VALUES (NULL, 'system', p_action, 'company_registration', p_id,
            jsonb_build_object('email_sha256', encode(sha256(convert_to(lower(COALESCE(p_email, '')), 'UTF8')), 'hex'))
            || COALESCE(p_extra, '{}'::jsonb));
END $$;

-- Public submit. Returns an outcome the API never shows the applicant (every
-- outcome gets the same response): created | resent | already_queued |
-- account_exists | throttled.
-- p_token_hash NULL means the deployment does not send mail: the row goes
-- straight to pending_review with email_verified_at NULL (flagged in the console).
CREATE OR REPLACE FUNCTION syntropy_registration_submit(
    p_app jsonb, p_ip_hash bytea,
    p_token_hash bytea, p_token_expires timestamptz,
    p_verify_subject text, p_verify_body text,
    p_exists_subject text, p_exists_body text)
RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_email text := lower(btrim(p_app->>'email'));
    v_id uuid;
    v_status text;
    v_sent int;
BEGIN
    IF v_email IS NULL OR length(v_email) < 3 THEN
        RAISE EXCEPTION 'invalid registration' USING ERRCODE = '22023';
    END IF;

    IF EXISTS (SELECT 1 FROM users WHERE email = v_email) THEN  -- citext, unique index
        -- At most one "you already have an account" note per address per day.
        IF p_exists_body IS NOT NULL AND NOT EXISTS (
            SELECT 1 FROM platform_emails
            WHERE kind = 'registration_account_exists' AND to_email = v_email
              AND created_at > now() - interval '24 hours') THEN
            INSERT INTO platform_emails (kind, to_email, subject, body_text, template)
            VALUES ('registration_account_exists', v_email, p_exists_subject, p_exists_body, 'registration_account_exists.v1');
        END IF;
        PERFORM syntropy_registration_audit('registration.duplicate_account', NULL, v_email, '{}'::jsonb);
        RETURN 'account_exists';
    END IF;

    SELECT id, status, verify_sent_count INTO v_id, v_status, v_sent
    FROM company_registrations
    WHERE email = v_email AND status IN ('pending_verification', 'pending_review')
    FOR UPDATE;

    IF v_id IS NOT NULL THEN
        IF v_status = 'pending_review' THEN
            PERFORM syntropy_registration_audit('registration.resubmitted', v_id, v_email,
                jsonb_build_object('status', v_status));
            RETURN 'already_queued';
        END IF;
        -- pending_verification: rotate the link (max 5 sends per application).
        IF v_sent >= 5 THEN
            RETURN 'throttled';
        END IF;
        UPDATE company_registrations
        SET verify_token_hash = p_token_hash, verify_expires_at = p_token_expires,
            verify_sent_count = verify_sent_count + 1, updated_at = now()
        WHERE id = v_id;
        IF p_verify_body IS NOT NULL THEN
            INSERT INTO platform_emails (kind, to_email, subject, body_text, template)
            VALUES ('registration_verify', v_email, p_verify_subject, p_verify_body, 'registration_verify.v1');
        END IF;
        PERFORM syntropy_registration_audit('registration.verification_resent', v_id, v_email, '{}'::jsonb);
        RETURN 'resent';
    END IF;

    INSERT INTO company_registrations (
        status, company_name, contact_name, email, phone_e164, state, city,
        business_type, expected_sites, expected_routers, heard_from, notes,
        consent_version, marketing_opt_in, verify_token_hash, verify_expires_at,
        verify_sent_count, submit_ip_hash)
    VALUES (
        CASE WHEN p_token_hash IS NULL THEN 'pending_review' ELSE 'pending_verification' END,
        btrim(p_app->>'company_name'), btrim(p_app->>'contact_name'), v_email,
        NULLIF(p_app->>'phone_e164', ''), p_app->>'state', btrim(p_app->>'city'),
        p_app->>'business_type', p_app->>'expected_sites', p_app->>'expected_routers',
        NULLIF(p_app->>'heard_from', ''), NULLIF(btrim(COALESCE(p_app->>'notes', '')), ''),
        p_app->>'consent_version', COALESCE((p_app->>'marketing_opt_in')::boolean, false),
        p_token_hash, p_token_expires,
        CASE WHEN p_token_hash IS NULL THEN 0 ELSE 1 END, p_ip_hash)
    RETURNING id INTO v_id;

    IF p_token_hash IS NOT NULL AND p_verify_body IS NOT NULL THEN
        INSERT INTO platform_emails (kind, to_email, subject, body_text, template)
        VALUES ('registration_verify', v_email, p_verify_subject, p_verify_body, 'registration_verify.v1');
    END IF;
    PERFORM syntropy_registration_audit('registration.submitted', v_id, v_email,
        jsonb_build_object('email_verification', p_token_hash IS NOT NULL));
    RETURN 'created';
EXCEPTION WHEN unique_violation THEN
    -- A concurrent submit for the same email won the race; same answer.
    RETURN 'already_queued';
END $$;

-- Public verify. ok | invalid (unknown, used, or expired: one answer).
CREATE OR REPLACE FUNCTION syntropy_registration_verify(
    p_token_hash bytea, p_received_subject text, p_received_body text)
RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    r record;
BEGIN
    SELECT id, email INTO r FROM company_registrations
    WHERE verify_token_hash = p_token_hash AND status = 'pending_verification'
      AND verify_expires_at > now()
    FOR UPDATE;
    IF NOT FOUND THEN
        RETURN 'invalid';
    END IF;
    UPDATE company_registrations
    SET status = 'pending_review', email_verified_at = now(),
        verify_token_hash = NULL, verify_expires_at = NULL, updated_at = now()
    WHERE id = r.id;
    IF p_received_body IS NOT NULL THEN
        INSERT INTO platform_emails (kind, to_email, subject, body_text, template)
        VALUES ('registration_received', r.email, p_received_subject, p_received_body, 'registration_received.v1');
    END IF;
    PERFORM syntropy_registration_audit('registration.email_verified', r.id, r.email, '{}'::jsonb);
    RETURN 'ok';
END $$;

-- Console reads.
CREATE OR REPLACE FUNCTION platform_list_registrations(p_status text, p_q text, p_limit int, p_offset int)
RETURNS TABLE(id uuid, status text, company_name text, contact_name text, email text,
              state text, city text, business_type text, expected_sites text, expected_routers text,
              email_verified boolean, created_at timestamptz, reviewed_at timestamptz, org_id uuid,
              total bigint)
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    v_q text := NULLIF(btrim(COALESCE(p_q, '')), '');
BEGIN
    PERFORM syntropy_platform_guard();
    RETURN QUERY
    SELECT r.id, r.status, r.company_name, r.contact_name, r.email, r.state, r.city,
           r.business_type, r.expected_sites, r.expected_routers,
           r.email_verified_at IS NOT NULL, r.created_at, r.reviewed_at, r.org_id,
           count(*) OVER ()
    FROM company_registrations r
    WHERE (p_status IS NULL OR p_status = '' OR r.status = p_status)
      AND (v_q IS NULL OR r.company_name ILIKE '%' || v_q || '%' OR r.email ILIKE '%' || v_q || '%'
           OR r.contact_name ILIKE '%' || v_q || '%')
    ORDER BY r.created_at DESC
    LIMIT LEAST(GREATEST(COALESCE(p_limit, 50), 1), 200)
    OFFSET GREATEST(COALESCE(p_offset, 0), 0);
END $$;

CREATE OR REPLACE FUNCTION platform_get_registration(p_id uuid)
RETURNS TABLE(id uuid, status text, company_name text, contact_name text, email text, phone_e164 text,
              state text, city text, business_type text, expected_sites text, expected_routers text,
              heard_from text, notes text, consent_version text, consented_at timestamptz,
              marketing_opt_in boolean, email_verified_at timestamptz, reviewed_by_email text,
              reviewed_at timestamptz, reject_reason text, org_id uuid, plan_id uuid,
              created_at timestamptz)
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
    PERFORM syntropy_platform_guard();
    RETURN QUERY
    SELECT r.id, r.status, r.company_name, r.contact_name, r.email, r.phone_e164, r.state, r.city,
           r.business_type, r.expected_sites, r.expected_routers, r.heard_from, r.notes,
           r.consent_version, r.consented_at, r.marketing_opt_in, r.email_verified_at,
           u.email::text, r.reviewed_at, r.reject_reason, r.org_id, r.plan_id, r.created_at
    FROM company_registrations r LEFT JOIN users u ON u.id = r.reviewed_by
    WHERE r.id = p_id;
END $$;

CREATE OR REPLACE FUNCTION platform_registration_counts()
RETURNS TABLE(status text, n bigint)
LANGUAGE plpgsql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
BEGIN
    PERFORM syntropy_platform_guard();
    RETURN QUERY SELECT r.status, count(*) FROM company_registrations r GROUP BY r.status;
END $$;

-- Console decisions. Approve is called after the API has created the org
-- through the normal console path; it only links and closes the application.
CREATE OR REPLACE FUNCTION syntropy_platform_registration_approved(p_actor uuid, p_id uuid, p_org uuid, p_plan uuid)
RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    r record;
BEGIN
    PERFORM syntropy_platform_guard();
    SELECT id, status, email INTO r FROM company_registrations WHERE id = p_id FOR UPDATE;
    IF NOT FOUND THEN
        RETURN 'not_found';
    END IF;
    IF r.status <> 'pending_review' THEN
        RETURN 'invalid';
    END IF;
    UPDATE company_registrations
    SET status = 'approved', org_id = p_org, plan_id = p_plan, reviewed_by = p_actor,
        reviewed_at = now(), verify_token_hash = NULL, verify_expires_at = NULL, updated_at = now()
    WHERE id = p_id;
    PERFORM syntropy_platform_audit(p_org, p_actor, 'platform.registration_approve', 'company_registration', p_id,
        jsonb_build_object('org_id', p_org, 'plan_id', p_plan,
                           'email_sha256', encode(sha256(convert_to(r.email, 'UTF8')), 'hex')));
    RETURN 'ok';
END $$;

CREATE OR REPLACE FUNCTION syntropy_platform_registration_reject(
    p_actor uuid, p_id uuid, p_reason text, p_subject text, p_body text)
RETURNS text
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    r record;
    v_reason text := NULLIF(btrim(COALESCE(p_reason, '')), '');
    v_mail uuid;
BEGIN
    PERFORM syntropy_platform_guard();
    IF v_reason IS NULL OR length(v_reason) < 3 OR length(v_reason) > 500 THEN
        RETURN 'invalid';
    END IF;
    SELECT id, status, email INTO r FROM company_registrations WHERE id = p_id FOR UPDATE;
    IF NOT FOUND THEN
        RETURN 'not_found';
    END IF;
    IF r.status NOT IN ('pending_verification', 'pending_review') THEN
        RETURN 'invalid';
    END IF;
    UPDATE company_registrations
    SET status = 'rejected', reject_reason = v_reason, reviewed_by = p_actor, reviewed_at = now(),
        verify_token_hash = NULL, verify_expires_at = NULL, updated_at = now()
    WHERE id = p_id;
    IF p_body IS NOT NULL THEN
        INSERT INTO platform_emails (kind, to_email, subject, body_text, template, created_by)
        VALUES ('registration_rejected', r.email, p_subject, p_body, 'registration_rejected.v1', p_actor)
        RETURNING id INTO v_mail;
    END IF;
    PERFORM syntropy_platform_audit(NULL, p_actor, 'platform.registration_reject', 'company_registration', p_id,
        jsonb_build_object('email_id', v_mail, 'notified', v_mail IS NOT NULL,
                           'email_sha256', encode(sha256(convert_to(r.email, 'UTF8')), 'hex')));
    RETURN 'ok';
END $$;

-- Worker retention job. Returns the number of rows deleted or scrubbed.
CREATE OR REPLACE FUNCTION syntropy_registration_purge()
RETURNS int
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    n_unverified int;
    n_rejected int;
    n_scrubbed int;
BEGIN
    DELETE FROM company_registrations
    WHERE status = 'pending_verification' AND created_at < now() - interval '30 days';
    GET DIAGNOSTICS n_unverified = ROW_COUNT;
    DELETE FROM company_registrations
    WHERE status = 'rejected' AND COALESCE(reviewed_at, updated_at) < now() - interval '90 days';
    GET DIAGNOSTICS n_rejected = ROW_COUNT;
    UPDATE company_registrations
    SET phone_e164 = NULL, notes = NULL, heard_from = NULL, submit_ip_hash = NULL,
        pii_scrubbed_at = now(), updated_at = now()
    WHERE status = 'approved' AND pii_scrubbed_at IS NULL
      AND reviewed_at < now() - interval '180 days';
    GET DIAGNOSTICS n_scrubbed = ROW_COUNT;
    IF n_unverified + n_rejected + n_scrubbed > 0 THEN
        INSERT INTO audit_logs (org_id, actor_type, action, entity_type, metadata)
        VALUES (NULL, 'system', 'registration.retention_purge', 'company_registration',
                jsonb_build_object('unverified_deleted', n_unverified, 'rejected_deleted', n_rejected,
                                   'approved_scrubbed', n_scrubbed));
    END IF;
    RETURN n_unverified + n_rejected + n_scrubbed;
END $$;

DO $$
DECLARE
    f text;
BEGIN
    REVOKE ALL ON FUNCTION syntropy_registration_audit(text, uuid, text, jsonb) FROM PUBLIC;
    REVOKE ALL ON FUNCTION syntropy_registration_purge() FROM PUBLIC;
    FOREACH f IN ARRAY ARRAY[
        'syntropy_registration_submit(jsonb, bytea, bytea, timestamptz, text, text, text, text)',
        'syntropy_registration_verify(bytea, text, text)',
        'platform_list_registrations(text, text, int, int)',
        'platform_get_registration(uuid)',
        'platform_registration_counts()',
        'syntropy_platform_registration_approved(uuid, uuid, uuid, uuid)',
        'syntropy_platform_registration_reject(uuid, uuid, text, text, text)'
    ] LOOP
        EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC', f);
        IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
            EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO syntropy_app', f);
        END IF;
    END LOOP;
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_worker') THEN
        GRANT EXECUTE ON FUNCTION syntropy_registration_purge() TO syntropy_worker;
    END IF;
END $$;
