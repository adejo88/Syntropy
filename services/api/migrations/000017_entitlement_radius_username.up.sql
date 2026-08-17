ALTER TABLE entitlements
    ADD COLUMN IF NOT EXISTS radius_username TEXT;

CREATE INDEX IF NOT EXISTS idx_entitlements_radius_username
    ON entitlements (org_id, radius_username)
    WHERE radius_username IS NOT NULL;
