-- Unused-code shelf life, distinct from entitlements.expires_at (the access
-- window after redemption). Server-side enforcement stays off until an
-- operator-approved commercial policy. Existing unused codes with a past
-- redeem_by continue to grant access.
ALTER TABLE vouchers
    ADD COLUMN IF NOT EXISTS redeem_by timestamptz;

COMMENT ON COLUMN vouchers.redeem_by IS
    'Unused-code shelf life. Distinct from entitlements.expires_at. Not enforced at redeem.';

UPDATE vouchers
   SET redeem_by = expires_at
 WHERE redeem_by IS NULL AND expires_at IS NOT NULL;
