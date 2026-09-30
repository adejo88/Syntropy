ALTER TABLE routers
    DROP COLUMN IF EXISTS mac_auth_password,
    DROP COLUMN IF EXISTS mac_auth_password_ciphertext,
    DROP COLUMN IF EXISTS mac_auth_password_dek_wrapped,
    DROP COLUMN IF EXISTS mac_auth_password_kms_key_id,
    DROP COLUMN IF EXISTS mac_auth_password_key_version;
