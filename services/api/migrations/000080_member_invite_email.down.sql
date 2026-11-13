DROP FUNCTION IF EXISTS syntropy_queue_member_invite(uuid, uuid, uuid, text, text, text);

DELETE FROM platform_emails WHERE kind = 'member_invite';

ALTER TABLE platform_emails DROP CONSTRAINT IF EXISTS platform_emails_kind_check;
ALTER TABLE platform_emails ADD CONSTRAINT platform_emails_kind_check
    CHECK (kind IN ('owner_invite', 'password_reset'));
