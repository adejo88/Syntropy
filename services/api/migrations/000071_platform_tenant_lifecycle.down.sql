DROP FUNCTION IF EXISTS syntropy_platform_email_outcome(uuid, boolean, text);
DROP FUNCTION IF EXISTS platform_list_emails(text, int);
DROP FUNCTION IF EXISTS syntropy_platform_comp(uuid, uuid, text);
DROP FUNCTION IF EXISTS syntropy_platform_extend_trial(uuid, uuid, int, text);
DROP FUNCTION IF EXISTS syntropy_platform_transfer_owner(uuid, uuid, uuid, text);
DROP FUNCTION IF EXISTS syntropy_platform_update_org(uuid, uuid, text);
DROP FUNCTION IF EXISTS syntropy_platform_finish_create(uuid, uuid, uuid, uuid, bytea, timestamptz, text, text);
DROP FUNCTION IF EXISTS syntropy_platform_guard();
DROP TABLE IF EXISTS platform_emails;
