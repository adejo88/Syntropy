DROP FUNCTION IF EXISTS syntropy_registration_purge();
DROP FUNCTION IF EXISTS syntropy_platform_registration_reject(uuid, uuid, text, text, text);
DROP FUNCTION IF EXISTS syntropy_platform_registration_approved(uuid, uuid, uuid, uuid);
DROP FUNCTION IF EXISTS platform_registration_counts();
DROP FUNCTION IF EXISTS platform_get_registration(uuid);
DROP FUNCTION IF EXISTS platform_list_registrations(text, text, int, int);
DROP FUNCTION IF EXISTS syntropy_registration_verify(bytea, text, text);
DROP FUNCTION IF EXISTS syntropy_registration_submit(jsonb, bytea, bytea, timestamptz, text, text, text, text);
DROP FUNCTION IF EXISTS syntropy_registration_audit(text, uuid, text, jsonb);

DELETE FROM platform_emails WHERE kind IN ('registration_verify', 'registration_received',
    'registration_rejected', 'registration_account_exists');
ALTER TABLE platform_emails DROP CONSTRAINT IF EXISTS platform_emails_kind_check;
ALTER TABLE platform_emails ADD CONSTRAINT platform_emails_kind_check
    CHECK (kind IN ('owner_invite', 'password_reset', 'member_invite'));

DROP TABLE IF EXISTS company_registrations;
