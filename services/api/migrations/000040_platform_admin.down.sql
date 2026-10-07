DROP INDEX IF EXISTS idx_users_setup_token;
ALTER TABLE users DROP COLUMN IF EXISTS setup_token_expires_at;
ALTER TABLE users DROP COLUMN IF EXISTS setup_token_hash;
ALTER TABLE users DROP COLUMN IF EXISTS is_platform_admin;
