-- Envelope-encrypt RouterOS API passwords (keep plaintext column for lazy migrate).
ALTER TABLE routers
    ADD COLUMN IF NOT EXISTS ros_api_password_ciphertext BYTEA,
    ADD COLUMN IF NOT EXISTS ros_api_password_dek_wrapped BYTEA,
    ADD COLUMN IF NOT EXISTS ros_api_password_kms_key_id TEXT,
    ADD COLUMN IF NOT EXISTS ros_api_password_key_version INT;
