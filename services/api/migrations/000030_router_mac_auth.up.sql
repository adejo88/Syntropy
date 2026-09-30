-- HP-16: per-router hotspot MAC-auth password (login-by=mac for registered
-- devices). KMS-wrapped like the ROS API password; plaintext column only when
-- KMS is unavailable (lab).
ALTER TABLE routers
    ADD COLUMN IF NOT EXISTS mac_auth_password TEXT,
    ADD COLUMN IF NOT EXISTS mac_auth_password_ciphertext BYTEA,
    ADD COLUMN IF NOT EXISTS mac_auth_password_dek_wrapped BYTEA,
    ADD COLUMN IF NOT EXISTS mac_auth_password_kms_key_id TEXT,
    ADD COLUMN IF NOT EXISTS mac_auth_password_key_version INT NOT NULL DEFAULT 0;
