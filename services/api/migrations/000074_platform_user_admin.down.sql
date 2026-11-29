DROP FUNCTION IF EXISTS syntropy_platform_issue_reset(uuid, uuid, bytea, timestamptz, text, text);
DROP FUNCTION IF EXISTS syntropy_platform_revoke_sessions(uuid, uuid);
DROP FUNCTION IF EXISTS syntropy_platform_unlock_user(uuid, uuid, text);
DROP FUNCTION IF EXISTS syntropy_platform_lock_user(uuid, uuid, text);
ALTER TABLE users
    DROP COLUMN IF EXISTS locked_by,
    DROP COLUMN IF EXISTS locked_reason,
    DROP COLUMN IF EXISTS locked_at;
