ALTER TABLE routers
    DROP COLUMN IF EXISTS ros_api_password_key_version,
    DROP COLUMN IF EXISTS ros_api_password_kms_key_id,
    DROP COLUMN IF EXISTS ros_api_password_dek_wrapped,
    DROP COLUMN IF EXISTS ros_api_password_ciphertext;
