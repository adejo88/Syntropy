DROP INDEX IF EXISTS idx_routers_hardening_pending;

ALTER TABLE router_bootstrap_artifacts
    DROP COLUMN IF EXISTS rsc_body_key_version,
    DROP COLUMN IF EXISTS rsc_body_kms_key_id,
    DROP COLUMN IF EXISTS rsc_body_dek_wrapped,
    DROP COLUMN IF EXISTS rsc_body_ciphertext;

ALTER TABLE routers
    DROP COLUMN IF EXISTS firmware,
    DROP COLUMN IF EXISTS board_name,
    DROP COLUMN IF EXISTS os_version,
    DROP COLUMN IF EXISTS router_admin_password_key_version,
    DROP COLUMN IF EXISTS router_admin_password_kms_key_id,
    DROP COLUMN IF EXISTS router_admin_password_dek_wrapped,
    DROP COLUMN IF EXISTS router_admin_password_ciphertext,
    DROP COLUMN IF EXISTS router_admin_password,
    DROP COLUMN IF EXISTS router_admin_user,
    DROP COLUMN IF EXISTS hardening_pushed_at;
