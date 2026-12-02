-- Every redemption of a shared voucher is its own entitlement
-- (source='voucher', source_id=voucher id). Resume and proof now look grants
-- up by source_id instead of vouchers.redeemed_entitlement_id.
CREATE INDEX IF NOT EXISTS idx_entitlements_voucher_grants
    ON entitlements (source_id, starts_at DESC)
    WHERE source = 'voucher';
