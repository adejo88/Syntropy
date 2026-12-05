-- Operator-approved unused-code shelf life: RedeemVoucher rejects a past
-- redeem_by for new grants. Existing entitlements keep expires_at.
COMMENT ON COLUMN vouchers.redeem_by IS
    'Unused-code shelf life. Distinct from entitlements.expires_at. Enforced at first redeem; existing grants keep entitlements.expires_at.';
