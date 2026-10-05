-- RB-06/08/12/13: router hardening auto-push, named admin credential,
-- sealed bootstrap artifacts, and RouterOS identity telemetry.

ALTER TABLE routers
    ADD COLUMN IF NOT EXISTS hardening_pushed_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS router_admin_user TEXT,
    ADD COLUMN IF NOT EXISTS router_admin_password TEXT,
    ADD COLUMN IF NOT EXISTS router_admin_password_ciphertext BYTEA,
    ADD COLUMN IF NOT EXISTS router_admin_password_dek_wrapped BYTEA,
    ADD COLUMN IF NOT EXISTS router_admin_password_kms_key_id TEXT,
    ADD COLUMN IF NOT EXISTS router_admin_password_key_version INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS os_version TEXT,
    ADD COLUMN IF NOT EXISTS board_name TEXT,
    ADD COLUMN IF NOT EXISTS firmware TEXT;

-- RB-12 (F8): bootstrap renders carry the org RADIUS secret, ROS API password
-- and MAC-auth password on every export — KMS-envelope them at rest. The
-- plaintext rsc_body column stays (kept for lab/no-KMS and for the later
-- contract migration); new rows with a KMS provider write '' into it.
ALTER TABLE router_bootstrap_artifacts
    ADD COLUMN IF NOT EXISTS rsc_body_ciphertext BYTEA,
    ADD COLUMN IF NOT EXISTS rsc_body_dek_wrapped BYTEA,
    ADD COLUMN IF NOT EXISTS rsc_body_kms_key_id TEXT,
    ADD COLUMN IF NOT EXISTS rsc_body_key_version INT NOT NULL DEFAULT 0;

-- Index for the RB-06 enqueue sweep in fleet.SyncHandshakes.
CREATE INDEX IF NOT EXISTS idx_routers_hardening_pending
    ON routers (status)
    WHERE hardening_pushed_at IS NULL AND bootstrap_secrets_delivered_at IS NOT NULL;
